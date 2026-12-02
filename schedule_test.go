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

var testFinalShift = FinalShift{
	UserPk:       "UC2CHRT5SD34X",
	UserEmail:    "alice@example.com",
	UserUsername: "alice",
	ShiftStart:   "2023-01-02T09:00:00Z",
	ShiftEnd:     "2023-01-02T17:00:00Z",
}

var testFinalShiftsBody = `{
	"user_pk": "UC2CHRT5SD34X",
	"user_email": "alice@example.com",
	"user_username": "alice",
	"shift_start": "2023-01-02T09:00:00Z",
  	"shift_end": "2023-01-02T17:00:00Z"
}`

func TestListFinalShifts(t *testing.T) {
	mux, server, client := setup(t)
	defer teardown(server)

	mux.HandleFunc("/api/v1/schedules/SBM7DV7BKFUYU/final_shifts", func(w http.ResponseWriter, r *http.Request) {
		testRequestMethod(t, r, "GET")
		fmt.Fprint(w, fmt.Sprintf(`{"count": 1, "next": null, "previous": null, "results": [%s]}`, testFinalShiftsBody))
	})

	options := &ListFinalShiftOptions{StartDate: "2023-01-02", EndDate: "2023-01-03"}

	finalShifts, _, err := client.Schedules.ListFinalShifts(options, "SBM7DV7BKFUYU")
	if err != nil {
		t.Fatal(err)
	}

	want := &PaginatedFinalShiftsResponse{
		PaginatedResponse: PaginatedResponse{
			Count:    1,
			Next:     nil,
			Previous: nil,
		},
		FinalShifts: []*FinalShift{
			&testFinalShift,
		},
	}
	if !reflect.DeepEqual(want, finalShifts) {
		t.Errorf("returned\n %+v, \nwant\n %+v", finalShifts, want)
	}
}
