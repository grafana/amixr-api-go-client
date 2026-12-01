package aapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

var key = "key"
var signal = "signal"
var source_link = "source_link"
var testIntegration = &Integration{
	ID:           "CFRPV98RPR1U8",
	TeamId:       "T3HRAP3K3IKOP",
	Name:         "Test Grafana",
	Type:         "grafana",
	Link:         "https://grafana_url/integrations/v1/grafana/mReAoNwDm0eMwKo1mTeTwYo/",
	InboundEmail: "",
	DefaultRoute: &DefaultRoute{
		ID: "RIYGUJXCPFHXY",
	},
	IncidentsCount: 0,
	Templates: &Templates{
		&key,
		&signal, // resolve signal;
		&signal, // ack signal
		&source_link,
		&TitleMessageImageTemplate{ // Slack
			nil,
			nil,
			nil,
		},
		&TitleMessageImageTemplate{ // Telegram
			nil,
			nil,
			nil,
		},
		&TitleMessageImageTemplate{ // MSTeams
			nil,
			nil,
			nil,
		},
		&TitleMessageImageTemplate{ // Web
			nil,
			nil,
			nil,
		},
		&TitleTemplate{ // PhoneCall
			nil,
		},
		&TitleTemplate{ // SMS
			nil,
		},
		&TitleMessageTemplate{ // Email
			nil,
			nil,
		},
		&TitleMessageTemplate{ // Mobile app
			nil,
			nil,
		},
	},
	Labels: []*Label{
		&Label{
			Key: KeyValueName{
				Name: "Flip",
			},
			Value: KeyValueName{
				Name: "Flop",
			},
		},
	},
	DynamicLabels: []*Label{
		&Label{
			Key: KeyValueName{
				Name: "severity",
			},
			Value: KeyValueName{
				Name: "{{ payload.severity }}",
			},
		},
	},
}

var testIntegrationBody = `{
	"id":"CFRPV98RPR1U8",
	"team_id":"T3HRAP3K3IKOP",
	"name":"Test Grafana",
	"type":"grafana",
	"link":"https://grafana_url/integrations/v1/grafana/mReAoNwDm0eMwKo1mTeTwYo/",
	"inbound_email": "",
	"default_route":{
	   "id":"RIYGUJXCPFHXY"
	},
	"incidents_count":0,
	"templates":{
	   "grouping_key":"key",
	   "source_link":"source_link",
	   "resolve_signal":"signal",
	   "acknowledge_signal":"signal",
	   "slack":{
		  "title":null,
		  "message":null,
		  "image_url":null
	   },
	   "web":{
		  "title":null,
		  "message":null,
		  "image_url":null
	   },
	   "sms":{
		  "title":null
	   },
	   "phone_call":{
		  "title":null
	   },
	   "telegram":{
		  "title":null,
		  "message":null,
		  "image_url":null
	   },
	   "email":{
		  "title":null,
		  "message":null
	   },
	   "msteams":{
		  "title":null,
		  "message":null,
		  "image_url":null
	   },
	   "mobile_app":{
		  "title":null,
		  "message":null
	   }
	},
	"labels":[
		{
			"key": {
				"name": "Flip"
			},
			"value": {
				"name": "Flop"
			}
		}
	],
	"dynamic_labels":[
		{
			"key": {
				"name": "severity"
			},
			"value": {
				"name": "{{ payload.severity }}"
			}
		}
	]
 }`

func TestCreateIntegration(t *testing.T) {
	mux, server, client := setup(t)
	defer teardown(server)

	mux.HandleFunc("/api/v1/integrations/", func(w http.ResponseWriter, r *http.Request) {
		testRequestMethod(t, r, "POST")
		fmt.Fprint(w, testIntegrationBody)
	})

	createOptions := &CreateIntegrationOptions{
		Name: "Test Grafana",
		Type: "grafana",
	}
	integration, _, err := client.Integrations.CreateIntegration(createOptions)

	if err != nil {
		t.Fatal(err)
	}

	want := testIntegration

	if !reflect.DeepEqual(want, integration) {
		t.Errorf("returned\n %+v\n want\n %+v\n", integration, want)
	}
}

func TestDeleteIntegration(t *testing.T) {
	mux, server, client := setup(t)
	defer teardown(server)

	mux.HandleFunc("/api/v1/integrations/CFRPV98RPR1U8/", func(w http.ResponseWriter, r *http.Request) {
		testRequestMethod(t, r, "DELETE")
	})

	options := &DeleteIntegrationOptions{}

	_, err := client.Integrations.DeleteIntegration("CFRPV98RPR1U8", options)
	if err != nil {
		t.Fatal(err)
	}
}

func TestListIntegrations(t *testing.T) {
	mux, server, client := setup(t)
	defer teardown(server)

	mux.HandleFunc("/api/v1/integrations/", func(w http.ResponseWriter, r *http.Request) {
		testRequestMethod(t, r, "GET")
		fmt.Fprintf(w, `{"count": 1, "next": null, "previous": null, "results": [%s]}`, testIntegrationBody)
	})

	options := &ListIntegrationOptions{}

	integrations, _, err := client.Integrations.ListIntegrations(options)
	if err != nil {
		t.Fatal(err)
	}

	want := &PaginatedIntegrationsResponse{
		PaginatedResponse: PaginatedResponse{
			Count:    1,
			Next:     nil,
			Previous: nil,
		},
		Integrations: []*Integration{
			testIntegration,
		},
	}
	if !reflect.DeepEqual(want, integrations) {

		t.Errorf(" returned\n %+v, \nwant\n %+v", integrations, want)
	}
}

func TestListIntegrations_Filters(t *testing.T) {
	tests := []struct {
		name    string
		options *ListIntegrationOptions
		want    url.Values
	}{
		{
			name:    "no filters",
			options: &ListIntegrationOptions{},
			want:    url.Values{},
		},
		{
			name:    "name and team",
			options: &ListIntegrationOptions{Name: "Grafana :blush:", TeamID: "T3HRAP3K3IKOP"},
			want:    url.Values{"name": {"Grafana :blush:"}, "team_id": {"T3HRAP3K3IKOP"}},
		},
		{
			name:    "no team",
			options: &ListIntegrationOptions{TeamID: NoTeamID},
			want:    url.Values{"team_id": {"null"}},
		},
		{
			name:    "page",
			options: &ListIntegrationOptions{ListOptions: ListOptions{Page: 2}, TeamID: "T3HRAP3K3IKOP"},
			want:    url.Values{"page": {"2"}, "team_id": {"T3HRAP3K3IKOP"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux, server, client := setup(t)
			defer teardown(server)

			mux.HandleFunc("/api/v1/integrations/", func(w http.ResponseWriter, r *http.Request) {
				testRequestMethod(t, r, "GET")
				if got := r.URL.Query(); !reflect.DeepEqual(tt.want, got) {
					t.Errorf("query returned\n %+v, \nwant\n %+v", got, tt.want)
				}
				fmt.Fprint(w, `{"count": 0, "next": null, "previous": null, "results": []}`)
			})

			if _, _, err := client.Integrations.ListIntegrations(tt.options); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUpdateIntegrationOptions_MarshalLabels(t *testing.T) {
	label := &Label{
		Key:   KeyValueName{Name: "severity"},
		Value: KeyValueName{Name: "critical"},
	}
	labelsWithValue := []*Label{label}
	emptyLabels := []*Label{}

	tests := []struct {
		name              string
		opts              UpdateIntegrationOptions
		wantLabels        string
		wantDynamicLabels string
	}{
		{
			name:              "nil labels and dynamic labels are omitted",
			opts:              UpdateIntegrationOptions{Name: "integration", TeamId: "team"},
			wantLabels:        "absent",
			wantDynamicLabels: "absent",
		},
		{
			name: "empty labels slice is sent as an empty array",
			opts: UpdateIntegrationOptions{
				Name:   "integration",
				TeamId: "team",
				Labels: &emptyLabels,
			},
			wantLabels:        "empty",
			wantDynamicLabels: "absent",
		},
		{
			name: "empty dynamic labels slice is sent as an empty array",
			opts: UpdateIntegrationOptions{
				Name:          "integration",
				TeamId:        "team",
				DynamicLabels: &emptyLabels,
			},
			wantLabels:        "absent",
			wantDynamicLabels: "empty",
		},
		{
			name: "both empty label lists are sent as empty arrays",
			opts: UpdateIntegrationOptions{
				Name:          "integration",
				TeamId:        "team",
				Labels:        EmptyLabelList(),
				DynamicLabels: EmptyLabelList(),
			},
			wantLabels:        "empty",
			wantDynamicLabels: "empty",
		},
		{
			name: "populated labels are sent",
			opts: UpdateIntegrationOptions{
				Name:   "integration",
				TeamId: "team",
				Labels: &labelsWithValue,
			},
			wantLabels:        "present",
			wantDynamicLabels: "absent",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(tt.opts)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}

			if got := jsonFieldState(t, body, "labels"); got != tt.wantLabels {
				t.Errorf("labels in request body = %q, want %q; body = %s", got, tt.wantLabels, body)
			}
			if got := jsonFieldState(t, body, "dynamic_labels"); got != tt.wantDynamicLabels {
				t.Errorf("dynamic_labels in request body = %q, want %q; body = %s", got, tt.wantDynamicLabels, body)
			}
		})
	}
}

func TestUpdateIntegration_LabelsRequestBody(t *testing.T) {
	tests := []struct {
		name              string
		opts              *UpdateIntegrationOptions
		wantLabels        string
		wantDynamicLabels string
	}{
		{
			name: "nil labels are omitted from update request body",
			opts: &UpdateIntegrationOptions{
				Name:   "integration",
				TeamId: "team",
			},
			wantLabels:        "absent",
			wantDynamicLabels: "absent",
		},
		{
			name: "empty labels slice is sent in update request body",
			opts: &UpdateIntegrationOptions{
				Name:   "integration",
				TeamId: "team",
				Labels: EmptyLabelList(),
			},
			wantLabels:        "empty",
			wantDynamicLabels: "absent",
		},
		{
			name: "empty dynamic labels slice is sent in update request body",
			opts: &UpdateIntegrationOptions{
				Name:          "integration",
				TeamId:        "team",
				DynamicLabels: EmptyLabelList(),
			},
			wantLabels:        "absent",
			wantDynamicLabels: "empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux, server, client := setup(t)
			defer teardown(server)

			mux.HandleFunc("/api/v1/integrations/CFRPV98RPR1U8/", func(w http.ResponseWriter, r *http.Request) {
				testRequestMethod(t, r, "PUT")

				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatalf("ReadAll() error = %v", err)
				}

				if got := jsonFieldState(t, body, "labels"); got != tt.wantLabels {
					t.Errorf("labels in request body = %q, want %q; body = %s", got, tt.wantLabels, body)
				}
				if got := jsonFieldState(t, body, "dynamic_labels"); got != tt.wantDynamicLabels {
					t.Errorf("dynamic_labels in request body = %q, want %q; body = %s", got, tt.wantDynamicLabels, body)
				}

				fmt.Fprint(w, testIntegrationBody)
			})

			_, _, err := client.Integrations.UpdateIntegration("CFRPV98RPR1U8", tt.opts)
			if err != nil {
				t.Fatalf("UpdateIntegration() error = %v", err)
			}
		})
	}
}

func jsonFieldState(t *testing.T, body []byte, field string) string {
	t.Helper()

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v; body = %s", err, body)
	}

	raw, ok := payload[field]
	if !ok {
		return "absent"
	}

	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "[]" {
		return "empty"
	}

	return "present"
}

func TestGetIntegration(t *testing.T) {
	mux, server, client := setup(t)
	defer teardown(server)

	mux.HandleFunc("/api/v1/integrations/CFRPV98RPR1U8/", func(w http.ResponseWriter, r *http.Request) {
		testRequestMethod(t, r, "GET")
		fmt.Fprint(w, testIntegrationBody)
	})

	options := &GetIntegrationOptions{}

	integration, _, err := client.Integrations.GetIntegration("CFRPV98RPR1U8", options)

	if err != nil {
		t.Fatal(err)
	}

	want := testIntegration

	if !reflect.DeepEqual(want, integration) {
		t.Errorf("returned\n %+v\n want\n %+v\n", integration, want)
	}
}

func TestIntegration_UnmarshalAcknowledgeTimeout(t *testing.T) {
	tests := []struct {
		name string
		body string
		want *int
	}{
		{name: "missing field", body: `{"id": "CFRPV98RPR1U8"}`, want: nil},
		{name: "null", body: `{"id": "CFRPV98RPR1U8", "acknowledge_timeout": null}`, want: nil},
		{name: "seconds", body: `{"id": "CFRPV98RPR1U8", "acknowledge_timeout": 1800}`, want: intPtr(1800)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var integration Integration
			if err := json.Unmarshal([]byte(tt.body), &integration); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(integration.AcknowledgeTimeout, tt.want) {
				t.Errorf("AcknowledgeTimeout = %v, want %v", integration.AcknowledgeTimeout, tt.want)
			}
		})
	}
}

func TestCreateIntegrationOptions_MarshalAcknowledgeTimeout(t *testing.T) {
	tests := []struct {
		name string
		opts CreateIntegrationOptions
		want string
	}{
		{name: "nil is omitted", opts: CreateIntegrationOptions{Type: "webhook"}, want: ""},
		{name: "value is sent", opts: CreateIntegrationOptions{Type: "webhook", AcknowledgeTimeout: intPtr(1800)}, want: "1800"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(tt.opts)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			if got := rawJSONField(t, body, "acknowledge_timeout"); got != tt.want {
				t.Errorf("acknowledge_timeout in request body = %q, want %q; body = %s", got, tt.want, body)
			}
		})
	}
}

func TestUpdateIntegration_AcknowledgeTimeoutRequestBody(t *testing.T) {
	tests := []struct {
		name string
		opts *UpdateIntegrationOptions
		want string
	}{
		{
			name: "nil is omitted so the server keeps the existing timeout",
			opts: &UpdateIntegrationOptions{Name: "integration", TeamId: "team"},
			want: "",
		},
		{
			name: "NullableInt(nil) is sent as null to turn the timeout off",
			opts: &UpdateIntegrationOptions{Name: "integration", TeamId: "team", AcknowledgeTimeout: NullableInt(nil)},
			want: "null",
		},
		{
			name: "NullableInt with a value sends the seconds",
			opts: &UpdateIntegrationOptions{Name: "integration", TeamId: "team", AcknowledgeTimeout: NullableInt(intPtr(2700))},
			want: "2700",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux, server, client := setup(t)
			defer teardown(server)

			mux.HandleFunc("/api/v1/integrations/CFRPV98RPR1U8/", func(w http.ResponseWriter, r *http.Request) {
				testRequestMethod(t, r, "PUT")

				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatalf("ReadAll() error = %v", err)
				}
				if got := rawJSONField(t, body, "acknowledge_timeout"); got != tt.want {
					t.Errorf("acknowledge_timeout in request body = %q, want %q; body = %s", got, tt.want, body)
				}

				fmt.Fprint(w, testIntegrationBody)
			})

			if _, _, err := client.Integrations.UpdateIntegration("CFRPV98RPR1U8", tt.opts); err != nil {
				t.Fatalf("UpdateIntegration() error = %v", err)
			}
		})
	}
}

// rawJSONField returns the raw JSON of a top-level field, or "" when the field is absent.
func rawJSONField(t *testing.T, body []byte, field string) string {
	t.Helper()

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v; body = %s", err, body)
	}

	return strings.TrimSpace(string(payload[field]))
}

func intPtr(i int) *int {
	return &i
}
