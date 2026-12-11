package aapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"
)

var testScheduleSlackChannelId = "TEST_SLACK_CHANNEL_ID"
var testScheduleSlackUserGroupId = "TEST_SLACK_USER_GROUP_ID"
var iCalUrl = "https://example.com/ical.ics"

var testSchedule = &Schedule{
	ID:             "SBM7DV7BKFUYU",
	TeamId:         "T3HRAP3K3IKOP",
	Name:           "Test Schedule",
	Type:           "ical",
	ICalUrlPrimary: &iCalUrl,
	Slack: &SlackSchedule{
		&testScheduleSlackChannelId,
		&testScheduleSlackUserGroupId,
	},
	OnCallNow: []string{"U4DNY931HHJS5", "U6RV9WPSL6DFW"},
}

var testScheduleBody = `{
	"id": "SBM7DV7BKFUYU",
	"team_id": "T3HRAP3K3IKOP",
	"type": "ical",
	"name": "Test Schedule",
	"ical_url_primary": "https://example.com/ical.ics",
	"slack": {
		"channel_id": "TEST_SLACK_CHANNEL_ID",
		"user_group_id": "TEST_SLACK_USER_GROUP_ID"
	},
	"on_call_now": [
		"U4DNY931HHJS5",
		"U6RV9WPSL6DFW"
	]
}`

func TestScheduleLabelPayloads(t *testing.T) {
	labels := []*Label{{Key: KeyValueName{Name: "env"}, Value: KeyValueName{Name: "prod"}}}
	for _, tc := range []struct {
		options any
		want    string
	}{
		{CreateScheduleOptions{Type: "web", Labels: labels}, `[{"key":{"name":"env"},"value":{"name":"prod"}}]`},
		{UpdateScheduleOptions{Labels: LabelList(labels)}, `[{"key":{"name":"env"},"value":{"name":"prod"}}]`},
		{UpdateScheduleOptions{Labels: EmptyLabelList()}, "[]"},
		{UpdateScheduleOptions{}, ""},
	} {
		b, err := json.Marshal(tc.options)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(b, &body); err != nil {
			t.Fatal(err)
		}
		if got := string(body["labels"]); got != tc.want {
			t.Errorf("labels = %q, want %q", got, tc.want)
		}
	}
}

func TestCreateSchedule(t *testing.T) {
	mux, server, client := setup(t)
	defer teardown(server)

	mux.HandleFunc("/api/v1/schedules/", func(w http.ResponseWriter, r *http.Request) {
		testRequestMethod(t, r, "POST")
		fmt.Fprint(w, testScheduleBody)
	})

	createOptions := &CreateScheduleOptions{
		Name: "Test Schedule",
		Slack: &SlackSchedule{
			&testScheduleSlackChannelId,
			&testScheduleSlackUserGroupId,
		},
	}
	schedule, _, err := client.Schedules.CreateSchedule(createOptions)

	if err != nil {
		t.Fatal(err)
	}

	want := testSchedule

	if !reflect.DeepEqual(want, schedule) {
		t.Errorf("returned\n %+v\n want\n %+v\n", schedule, want)
	}
}

func TestDeleteSchedule(t *testing.T) {
	mux, server, client := setup(t)
	defer teardown(server)

	mux.HandleFunc("/api/v1/schedules/SBM7DV7BKFUYU/", func(w http.ResponseWriter, r *http.Request) {
		testRequestMethod(t, r, "DELETE")
	})

	options := &DeleteScheduleOptions{}

	_, err := client.Schedules.DeleteSchedule("SBM7DV7BKFUYU", options)
	if err != nil {
		t.Fatal(err)
	}
}

func TestListSchedules(t *testing.T) {
	mux, server, client := setup(t)
	defer teardown(server)

	mux.HandleFunc("/api/v1/schedules/", func(w http.ResponseWriter, r *http.Request) {
		testRequestMethod(t, r, "GET")
		fmt.Fprintf(w, `{"count": 1, "next": null, "previous": null, "results": [%s]}`, testScheduleBody)
	})

	options := &ListScheduleOptions{}

	schedules, _, err := client.Schedules.ListSchedules(options)
	if err != nil {
		t.Fatal(err)
	}

	want := &PaginatedSchedulesResponse{
		PaginatedResponse: PaginatedResponse{
			Count:    1,
			Next:     nil,
			Previous: nil,
		},
		Schedules: []*Schedule{
			testSchedule,
		},
	}
	if !reflect.DeepEqual(want, schedules) {
		t.Errorf("returned\n %+v, \nwant\n %+v", schedules, want)
	}
}

func TestGetSchedule(t *testing.T) {
	mux, server, client := setup(t)
	defer teardown(server)

	mux.HandleFunc("/api/v1/schedules/SBM7DV7BKFUYU/", func(w http.ResponseWriter, r *http.Request) {
		testRequestMethod(t, r, "GET")
		fmt.Fprint(w, testScheduleBody)
	})

	options := &GetScheduleOptions{}

	schedule, _, err := client.Schedules.GetSchedule("SBM7DV7BKFUYU", options)

	if err != nil {
		t.Fatal(err)
	}

	want := testSchedule

	if !reflect.DeepEqual(want, schedule) {
		t.Errorf("returned\n %+v\n want\n %+v\n", schedule, want)
	}
}

func TestScheduleNotificationSettingsPayloads(t *testing.T) {
	freq, empty := 1, 3
	mention := false
	reports := []int{1}
	none := []int{}

	for _, tc := range []struct {
		name    string
		options any
		want    map[string]string
	}{
		{"create set", CreateScheduleOptions{Type: "web", NotifyOnCallShiftFreq: &freq, MentionOnCallStart: &mention, MentionOnCallNext: &mention, NotifyEmptyOnCall: &empty, EnabledReports: &reports},
			map[string]string{"notify_oncall_shift_freq": "1", "mention_oncall_start": "false", "mention_oncall_next": "false", "notify_empty_oncall": "3", "enabled_reports": "[1]"}},
		{"update disable reports", UpdateScheduleOptions{EnabledReports: &none},
			map[string]string{"enabled_reports": "[]"}},
		{"update omitted", UpdateScheduleOptions{}, map[string]string{}},
	} {
		b, err := json.Marshal(tc.options)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(b, &body); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"notify_oncall_shift_freq", "mention_oncall_start", "mention_oncall_next", "notify_empty_oncall", "enabled_reports"} {
			got, present := body[k]
			want, wantPresent := tc.want[k]
			if present != wantPresent || string(got) != want {
				t.Errorf("%s: %s = %q (present=%v), want %q (present=%v)", tc.name, k, got, present, want, wantPresent)
			}
		}
	}
}

func TestGetScheduleNotificationSettings(t *testing.T) {
	mux, server, client := setup(t)
	defer teardown(server)

	mux.HandleFunc("/api/v1/schedules/SBM7DV7BKFUYU/", func(w http.ResponseWriter, r *http.Request) {
		testRequestMethod(t, r, "GET")
		fmt.Fprint(w, `{"id": "SBM7DV7BKFUYU", "notify_oncall_shift_freq": 0, "mention_oncall_start": true, "mention_oncall_next": false, "notify_empty_oncall": 2, "enabled_reports": []}`)
	})

	s, _, err := client.Schedules.GetSchedule("SBM7DV7BKFUYU", &GetScheduleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if s.NotifyOnCallShiftFreq == nil || *s.NotifyOnCallShiftFreq != 0 ||
		s.MentionOnCallStart == nil || !*s.MentionOnCallStart ||
		s.MentionOnCallNext == nil || *s.MentionOnCallNext ||
		s.NotifyEmptyOnCall == nil || *s.NotifyEmptyOnCall != 2 ||
		s.EnabledReports == nil || len(*s.EnabledReports) != 0 {
		t.Errorf("unexpected notification settings: %+v", s)
	}
}
