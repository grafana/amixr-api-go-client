package aapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/go-querystring/query"
	"github.com/hashicorp/go-retryablehttp"
)

const (
	apiVersionPath            = "api/v1/"
	defaultUserAgent          = "amixr-api-go-client"
	grafanaIRMAppSettingsPath = "api/plugins/grafana-irm-app/settings"
	defaultOnCallURL          = "https://oncall-prod-us-central-0.grafana.net/oncall"

	// pluginLookupHint tells users how to make the plugin-settings lookup succeed.
	pluginLookupHint = "ensure the Grafana IRM app is installed and enabled for this stack " +
		"and that the Grafana auth token has the plugins.app:access permission"
)

// Plugin settings lookup timing. Three attempts must fit in the overall budget:
// 3*5s of attempts plus 0.5s and 1s of backoff is 16.5s, under 17s. The retry
// waits are part of that formula, so change them together with the budget.
const (
	pluginLookupBudget         = 17 * time.Second
	pluginLookupAttemptTimeout = 5 * time.Second
	pluginLookupRetryWaitMin   = 500 * time.Millisecond
	pluginLookupRetryWaitMax   = 2 * time.Second
)

// NoTeamID is the team_id filter value that matches objects that do not belong to a team.
// It is supported by integrations and alert groups, but not by users.
const NoTeamID = "null"

type ListOptions struct {
	Page int `url:"page,omitempty" json:"page,omitempty"`
}

type PaginatedResponse struct {
	Count    int     `json:"count"`
	Next     *string `json:"next"`
	Previous *string `json:"previous"`
}

type Client struct {
	// HTTP client used to communicate with the API.
	client     *retryablehttp.Client
	token      string
	grafanaURL *url.URL
	UserAgent  string

	// baseURL returns the OnCall API base URL. It is a constant for clients built
	// with a concrete URL, and a sync.OnceValues lookup for autodiscovery clients.
	baseURL func() (*url.URL, error)

	// Set only by NewWithGrafanaAutodiscovery; used for lazy base-URL resolution.
	grafanaAuthToken  string
	configuredBaseURL string
	warnMu            sync.Mutex
	warnings          []string

	// Plugin settings lookup timeouts. Zero means use the defaults below.
	// Only tests override them.
	pluginLookupBudget   time.Duration
	pluginAttemptTimeout time.Duration

	// List of Services. Keep in sync with func newClient
	Alerts                *AlertService
	AlertGroups           *AlertGroupService
	Integrations          *IntegrationService
	EscalationChains      *EscalationChainService
	Escalations           *EscalationService
	Users                 *UserService
	Schedules             *ScheduleService
	Routes                *RouteService
	SlackChannels         *SlackChannelService
	UserGroups            *UserGroupService
	OnCallShifts          *OnCallShiftService
	Teams                 *TeamService
	TeamHours             *TeamHoursService
	Webhooks              *WebhookService
	UserNotificationRules *UserNotificationRuleService
}

func NewWithGrafanaURL(base_url, token, grafana_url string) (*Client, error) {
	if base_url == "" {
		return nil, fmt.Errorf("BaseUrl required")
	}
	client, err := newClient(grafana_url)
	if err != nil {
		return nil, err
	}
	if err := client.setBaseURL(base_url); err != nil {
		return nil, err
	}
	client.token = token
	return client, nil
}

func New(base_url, token string) (*Client, error) {
	if base_url == "" {
		return nil, fmt.Errorf("BaseUrl required")
	}
	client, err := newClient("")
	if err != nil {
		return nil, err
	}
	if err := client.setBaseURL(base_url); err != nil {
		return nil, err
	}
	client.token = token
	return client, nil
}

// NewWithGrafanaAutodiscovery creates a client whose OnCall backend URL is
// resolved lazily on first request (see EnsureBaseURL): from the grafana-irm-app
// plugin settings, then oncallURL. A built-in default is used only when the
// plugin lookup is not possible (no grafanaURL or grafanaAuthToken). If the
// lookup fails and oncallURL is empty, EnsureBaseURL and NewRequest return an
// error rather than guessing the OnCall region. grafanaAuthToken is a Grafana
// service account token; it authenticates the plugin-settings lookup.
// oncallToken authenticates OnCall API calls and falls back to grafanaAuthToken
// when empty.
func NewWithGrafanaAutodiscovery(grafanaURL, grafanaAuthToken, oncallToken, oncallURL string) (*Client, error) {
	client, err := newClient(grafanaURL)
	if err != nil {
		return nil, err
	}
	if oncallToken == "" {
		oncallToken = grafanaAuthToken
	}
	client.token = oncallToken
	client.grafanaAuthToken = grafanaAuthToken
	client.configuredBaseURL = oncallURL
	client.baseURL = sync.OnceValues(client.resolveBaseURL)
	return client, nil
}

func newClient(grafana_url string) (*Client, error) {
	c := &Client{}

	// retryablehttp.Client will retry up to 4 times on recoverable errors (429, 5xx, and low-level network errors)
	c.client = retryablehttp.NewClient()

	err := c.setGrafanaURL(grafana_url)
	if err != nil {
		return nil, err
	}

	c.UserAgent = defaultUserAgent

	// Create services. Keep in sync with Client struct
	c.Alerts = NewAlertService(c)
	c.AlertGroups = NewAlertGroupService(c)
	c.Integrations = NewIntegrationService(c)
	c.EscalationChains = NewEscalationChainService(c)
	c.Escalations = NewEscalationService(c)
	c.Users = NewUserService(c)
	c.Schedules = NewScheduleService(c)
	c.Routes = NewRouteService(c)
	c.SlackChannels = NewSlackChannelService(c)
	c.UserGroups = NewUserGroupService(c)
	c.OnCallShifts = NewOnCallShiftService(c)
	c.Teams = NewTeamService(c)
	c.TeamHours = NewTeamHoursService(c)
	c.Webhooks = NewWebhookService(c)
	c.UserNotificationRules = NewUserNotificationRuleService(c)

	return c, nil
}

func (c *Client) setBaseURL(urlStr string) error {
	baseURL, err := parseBaseURL(urlStr)
	if err != nil {
		return err
	}
	c.baseURL = func() (*url.URL, error) { return baseURL, nil }

	return nil
}

func parseBaseURL(urlStr string) (*url.URL, error) {
	if !strings.HasSuffix(urlStr, "/") {
		urlStr += "/"
	}

	baseURL, err := url.Parse(urlStr)
	if err != nil {
		return nil, err
	}

	if !strings.HasSuffix(baseURL.Path, apiVersionPath) {
		baseURL.Path += apiVersionPath
	}

	return baseURL, nil
}

func (c *Client) setGrafanaURL(urlStr string) error {
	if urlStr != "" {
		grafanaUrl, err := url.Parse(urlStr)
		if err != nil {
			return err
		}
		c.grafanaURL = grafanaUrl
	}

	return nil
}

func (c *Client) NewRequest(method, path string, opt interface{}) (*retryablehttp.Request, error) {
	// Resolves lazily if a caller never called EnsureBaseURL; cached after the first call.
	baseURL, err := c.baseURL()
	if err != nil {
		return nil, err
	}

	u := *baseURL
	unescaped, err := url.PathUnescape(path)
	if err != nil {
		return nil, err
	}

	// Set the encoded path data
	u.RawPath = baseURL.Path + path
	u.Path = baseURL.Path + unescaped

	// Create a request specific headers map.
	reqHeaders := make(http.Header)
	reqHeaders.Set("Accept", "application/json")
	reqHeaders.Set("Authorization", c.token)
	if c.grafanaURL != nil {
		reqHeaders.Set("X-Grafana-URL", c.grafanaURL.String())
	}
	if c.UserAgent != "" {
		reqHeaders.Set("User-Agent", c.UserAgent)
	}

	var body interface{}
	switch {
	case method == "POST" || method == "PUT":
		reqHeaders.Set("Content-Type", "application/json")

		if opt != nil {
			body, err = json.Marshal(opt)
			if err != nil {
				return nil, err
			}
		}
	case opt != nil:
		q, err := query.Values(opt)
		if err != nil {
			return nil, err
		}
		u.RawQuery = q.Encode()
	}

	req, err := retryablehttp.NewRequest(method, u.String(), body)
	if err != nil {
		return nil, err
	}

	// Set the request specific headers.
	for k, v := range reqHeaders {
		req.Header[k] = v
	}

	return req, nil
}

// Do sends an API request and returns the API response. The API response is
// JSON decoded and stored in the value pointed to by v, or returned as an
// error if an API error has occurred.
func (c *Client) Do(req *retryablehttp.Request, v interface{}) (*http.Response, error) {
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	err = CheckResponse(resp)
	if err != nil {
		// Even though there was an error, we still return the response
		// in case the caller wants to inspect it further.
		return resp, err
	}

	if v != nil {
		if w, ok := v.(io.Writer); ok {
			_, err = io.Copy(w, resp.Body)
		} else {
			err = json.NewDecoder(resp.Body).Decode(v)
		}
	}

	return resp, err
}

func CheckResponse(r *http.Response) error {
	switch r.StatusCode {
	case 200, 201, 202, 204, 304:
		return nil
	}

	errorResponse := &ErrorResponse{Response: r}
	data, err := io.ReadAll(r.Body)
	if err == nil && data != nil {
		errorResponse.Body = data

		// Very naive realization if handling errors messages
		var rawError interface{}
		if err := json.Unmarshal(data, &rawError); err != nil {
			errorResponse.Message = "failed to parse unknown error format"
		} else {
			errorResponse.Message = parseError(rawError)
		}
	}
	if err != nil {
		return err
	}

	return errorResponse
}

func parseError(raw interface{}) string {
	switch raw := raw.(type) {
	case string:
		return raw

	case []interface{}:
		var errs []string
		for _, v := range raw {
			errs = append(errs, parseError(v))
		}
		return fmt.Sprintf("[%s]", strings.Join(errs, ", "))

	case map[string]interface{}:
		var errs []string
		for k, v := range raw {
			errs = append(errs, fmt.Sprintf("{%s: %s}", k, parseError(v)))
		}
		sort.Strings(errs)
		return strings.Join(errs, ", ")

	default:
		return fmt.Sprintf("failed to parse unexpected error type: %T", raw)
	}
}

type ErrorResponse struct {
	Body     []byte
	Response *http.Response
	Message  string
}

func (e *ErrorResponse) Error() string {
	path, _ := url.QueryUnescape(e.Response.Request.URL.Path)
	u := fmt.Sprintf("%s://%s%s", e.Response.Request.URL.Scheme, e.Response.Request.URL.Host, path)
	return fmt.Sprintf("%s %s: %d %s", e.Response.Request.Method, u, e.Response.StatusCode, e.Message)
}

// SetHTTPClient sets the HTTP client used for OnCall API requests and, for
// clients created with NewWithGrafanaAutodiscovery, for the grafana-irm-app
// plugin settings lookup, for example to supply a custom transport, TLS
// configuration, or redirect policy. With autodiscovery it must be able to
// reach both Grafana and OnCall. Retries are still applied around it. It must
// be called before the client makes any requests.
func (c *Client) SetHTTPClient(httpClient *http.Client) {
	c.client.HTTPClient = httpClient
}

// SetRetryPolicy sets the policy that decides whether to retry OnCall API requests.
// Use it with SetHTTPClient to stop retrying errors such as dials refused by a
// custom transport. Call it before making requests. A nil policy restores
// retryablehttp.DefaultRetryPolicy. The Grafana plugin settings lookup uses
// its own retry policy.
func (c *Client) SetRetryPolicy(policy retryablehttp.CheckRetry) {
	if policy == nil {
		policy = retryablehttp.DefaultRetryPolicy
	}
	c.client.CheckRetry = policy
}

// BaseURL returns a copy of the OnCall API base URL, resolving it first for
// autodiscovery clients. It returns nil if resolution failed (see EnsureBaseURL).
func (c *Client) BaseURL() *url.URL {
	baseURL, err := c.baseURL()
	if err != nil {
		return nil
	}
	u := *baseURL
	return &u
}

func (c *Client) GrafanaURL() *url.URL {
	if c.grafanaURL == nil {
		return nil
	}
	u := *c.grafanaURL
	return &u
}

// EnsureBaseURL resolves the OnCall backend URL if it has not been resolved yet.
// It is safe to call multiple times and concurrently; resolution runs at most
// once and is a no-op for clients constructed with a concrete base URL. It
// returns an error when the plugin lookup was possible but failed and no
// oncallURL is configured, or when oncallURL is invalid. The result, including
// an error, is cached for the life of the client. The first call blocks while
// the lookup runs (up to 17s) and concurrent callers wait for the same lookup.
// ctx is currently unused: the lookup runs with its own timeout so that its
// result does not depend on the first caller's context.
func (c *Client) EnsureBaseURL(ctx context.Context) error {
	_, err := c.baseURL()
	return err
}

// resolveBaseURL determines the OnCall base URL from the grafana-irm-app plugin
// settings, then oncallURL. The default OnCall URL is used only when the lookup
// is not possible (no Grafana URL or auth token), never after a failed lookup.
func (c *Client) resolveBaseURL() (*url.URL, error) {
	if c.grafanaURL == nil || c.grafanaAuthToken == "" {
		if c.configuredBaseURL != "" {
			return c.parseConfiguredBaseURL()
		}
		return parseBaseURL(defaultOnCallURL)
	}

	baseURL, err := c.discoverBaseURL()
	if err == nil {
		return baseURL, nil
	}
	if c.configuredBaseURL == "" {
		return nil, fmt.Errorf("could not determine the OnCall backend URL (%s, or set oncall_url): %w", pluginLookupHint, err)
	}
	configuredURL, configuredErr := c.parseConfiguredBaseURL()
	if configuredErr != nil {
		return nil, configuredErr
	}
	c.addWarning(fmt.Sprintf(
		"Could not determine the OnCall backend URL from the grafana-irm-app plugin settings: %s. "+
			"Falling back to oncall_url. To stop relying on oncall_url, %s.",
		err, pluginLookupHint,
	))
	return configuredURL, nil
}

// discoverBaseURL reads the OnCall base URL from the grafana-irm-app plugin
// settings and checks that it is an absolute http(s) URL.
func (c *Client) discoverBaseURL() (*url.URL, error) {
	pluginURL, err := c.fetchOnCallURLFromPlugin(context.Background())
	if err != nil {
		return nil, err
	}
	baseURL, err := parseBaseURL(pluginURL)
	if err == nil && ((baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.Host == "") {
		err = fmt.Errorf("not an absolute http(s) URL")
	}
	if err != nil {
		return nil, fmt.Errorf("invalid onCallApiUrl %q in grafana-irm-app plugin settings: %w", pluginURL, err)
	}
	return baseURL, nil
}

func (c *Client) parseConfiguredBaseURL() (*url.URL, error) {
	baseURL, err := parseBaseURL(c.configuredBaseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid oncall_url %q: %w", c.configuredBaseURL, err)
	}
	return baseURL, nil
}

// fetchOnCallURLFromPlugin reads jsonData.onCallApiUrl from the grafana-irm-app
// plugin settings at GET {grafanaURL}/api/plugins/grafana-irm-app/settings.
func (c *Client) fetchOnCallURLFromPlugin(ctx context.Context) (string, error) {
	settingsURL, err := url.JoinPath(c.grafanaURL.String(), grafanaIRMAppSettingsPath)
	if err != nil {
		return "", fmt.Errorf("failed to build plugin settings URL: %w", err)
	}

	budget, attemptTimeout := c.pluginLookupBudget, c.pluginAttemptTimeout
	if budget <= 0 {
		budget = pluginLookupBudget
	}
	if attemptTimeout <= 0 {
		attemptTimeout = pluginLookupAttemptTimeout
	}

	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, settingsURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to build plugin settings request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	if token := strings.TrimSpace(c.grafanaAuthToken); token != "" && token != "anonymous" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := pluginSettingsHTTPClient(c.client.HTTPClient, attemptTimeout).Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to request plugin settings: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("plugin settings request returned status %d", resp.StatusCode)
	}

	var settings struct {
		JSONData struct {
			OnCallAPIURL string `json:"onCallApiUrl"`
		} `json:"jsonData"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&settings); err != nil {
		return "", fmt.Errorf("failed to decode plugin settings response: %w", err)
	}
	if settings.JSONData.OnCallAPIURL == "" {
		return "", fmt.Errorf("grafana-irm-app plugin settings did not contain an onCallApiUrl")
	}
	return settings.JSONData.OnCallAPIURL, nil
}

// pluginSettingsHTTPClient wraps httpClient in a low-retry client for the
// best-effort plugin-settings lookup so a missing plugin or unreachable Grafana
// fails fast. Each attempt gets its own attemptTimeout, so one hung connection
// cannot use the whole lookup budget. httpClient is copied, never modified.
//
// A per-attempt timeout surfaces as a url.Error while the lookup context is
// still alive, which retryablehttp's DefaultRetryPolicy retries. Once the
// lookup context is done, the policy stops retrying.
func pluginSettingsHTTPClient(httpClient *http.Client, attemptTimeout time.Duration) *http.Client {
	attemptClient := *httpClient
	if attemptClient.Timeout <= 0 || attemptClient.Timeout > attemptTimeout {
		attemptClient.Timeout = attemptTimeout
	}

	rc := retryablehttp.NewClient()
	rc.HTTPClient = &attemptClient
	rc.RetryMax = 2
	rc.RetryWaitMin = pluginLookupRetryWaitMin
	rc.RetryWaitMax = pluginLookupRetryWaitMax
	rc.Logger = nil
	return rc.StandardClient()
}

func (c *Client) addWarning(msg string) {
	c.warnMu.Lock()
	defer c.warnMu.Unlock()
	c.warnings = append(c.warnings, msg)
}

// Warnings returns and clears any warnings accumulated during OnCall URL
// resolution (e.g. a failed plugin lookup that fell back to oncallURL).
func (c *Client) Warnings() []string {
	c.warnMu.Lock()
	defer c.warnMu.Unlock()
	if len(c.warnings) == 0 {
		return nil
	}
	out := c.warnings
	c.warnings = nil
	return out
}
