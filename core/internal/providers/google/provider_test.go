package google

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/calendar/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"

	cal "github.com/duxlabs-dev/dux-calendar/core/internal/calendar"
)

func TestRespondToEventTargetsGoogleInstanceID(t *testing.T) {
	const self = "me@example.com"
	timed := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	allDay := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		ev        cal.Event
		instances string
		nextPage  string
		wantID    string
		wantErr   string
	}{
		{
			name:   "plain event",
			ev:     cal.Event{RemoteID: "single"},
			wantID: "single",
		},
		{
			name: "occurrence of a split series",
			ev:   cal.Event{RemoteID: "base_R20261207T090000", RecurringID: "base_R20261207T090000", OriginalStart: timed},
			instances: `{"items":[
				{"id":"base_20261207T090000Z","originalStartTime":{"dateTime":"2026-12-07T10:00:00+01:00"}},
				{"id":"base_20261221T090000Z","originalStartTime":{"dateTime":"2026-12-21T10:00:00+01:00"}}]}`,
			wantID: "base_20261221T090000Z",
		},
		{
			name: "all-day occurrence",
			ev:   cal.Event{RemoteID: "master", RecurringID: "master", OriginalStart: allDay, AllDay: true},
			instances: `{"items":[
				{"id":"master_20261220","originalStartTime":{"date":"2026-12-20"}},
				{"id":"master_20261221","originalStartTime":{"date":"2026-12-21"}}]}`,
			wantID: "master_20261221",
		},
		{
			name:      "occurrence on a later page",
			ev:        cal.Event{RemoteID: "master", RecurringID: "master", OriginalStart: timed},
			instances: `{"nextPageToken":"p2","items":[]}`,
			nextPage:  `{"items":[{"id":"master_20261221T090000Z","originalStartTime":{"dateTime":"2026-12-21T09:00:00Z"}}]}`,
			wantID:    "master_20261221T090000Z",
		},
		{
			name:   "synced exception row keeps its own id",
			ev:     cal.Event{RemoteID: "base_20261221T090000Z", RecurringID: "base_R20261207T090000", OriginalStart: timed},
			wantID: "base_20261221T090000Z",
		},
		{
			name:      "no instance at the occurrence start",
			ev:        cal.Event{RemoteID: "master", RecurringID: "master", OriginalStart: timed},
			instances: `{"items":[]}`,
			wantErr:   "no instance at 2026-12-21T09:00:00Z",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var patched []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				id := strings.TrimPrefix(r.URL.Path, "/calendars/primary/events/")
				switch {
				case r.Method == http.MethodGet && id == tc.ev.RemoteID+"/instances" && tc.instances != "":
					query := r.URL.Query()
					assert.Equal(t, tc.ev.OriginalStart.Format(time.RFC3339), query.Get("timeMin"))
					assert.Equal(t, tc.ev.OriginalStart.Add(24*time.Hour).Format(time.RFC3339), query.Get("timeMax"))
					assert.Equal(t, "nextPageToken,items(id,originalStartTime)", query.Get("fields"))
					page := map[string]string{"": tc.instances, "p2": tc.nextPage}[query.Get("pageToken")]
					_, _ = w.Write([]byte(page))
				case r.Method == http.MethodPatch && id == tc.wantID:
					var body calendar.Event
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					if assert.Len(t, body.Attendees, 1) {
						assert.Equal(t, "accepted", body.Attendees[0].ResponseStatus)
					}
					patched = append(patched, id)
					_, _ = w.Write([]byte(`{"id":"` + id + `","attendees":[{"email":"` + self + `","responseStatus":"accepted"}]}`))
				default:
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(`{"error":{"code":404,"message":"Not Found","errors":[{"reason":"notFound"}]}}`))
				}
			}))
			defer server.Close()
			svc, err := calendar.NewService(context.Background(), option.WithHTTPClient(server.Client()), option.WithEndpoint(server.URL+"/"))
			require.NoError(t, err)
			q, _ := fakeQuota()
			p := &Provider{account: cal.Account{ID: self, Kind: cal.AccountGoogle}, svc: svc, quota: q}
			tc.ev.Attendees = []cal.Attendee{{Email: self, Status: cal.ResponseNeedsAction}}

			updated, err := p.RespondToEvent(context.Background(), cal.Calendar{RemoteID: "primary"}, &tc.ev, cal.ResponseAccepted)

			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				require.Empty(t, patched)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []string{tc.wantID}, patched)
			assert.Equal(t, tc.wantID, updated.RemoteID)
		})
	}
}

func TestIsServiceDisabled(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "access not configured reason",
			err:  &googleapi.Error{Code: http.StatusForbidden, Errors: []googleapi.ErrorItem{{Reason: "accessNotConfigured"}}},
			want: true,
		},
		{
			name: "disabled message",
			err:  &googleapi.Error{Code: http.StatusForbidden, Message: "Google Tasks API has not been used in project 123 before or it is disabled."},
			want: true,
		},
		{
			name: "wrapped disabled error",
			err:  fmt.Errorf("list google task lists: %w", &googleapi.Error{Code: http.StatusForbidden, Errors: []googleapi.ErrorItem{{Reason: "accessNotConfigured"}}}),
			want: true,
		},
		{
			name: "forbidden for another reason",
			err:  &googleapi.Error{Code: http.StatusForbidden, Errors: []googleapi.ErrorItem{{Reason: "insufficientPermissions"}}},
			want: false,
		},
		{
			name: "unauthorized is not a disabled service",
			err:  &googleapi.Error{Code: http.StatusUnauthorized},
			want: false,
		},
		{
			name: "plain error",
			err:  errors.New("boom"),
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isServiceDisabled(tc.err); got != tc.want {
				t.Fatalf("isServiceDisabled = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsOptionalServiceUnavailable(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "service disabled",
			err:  &googleapi.Error{Code: http.StatusForbidden, Errors: []googleapi.ErrorItem{{Reason: "accessNotConfigured"}}},
			want: true,
		},
		{
			name: "missing scope reason",
			err:  &googleapi.Error{Code: http.StatusForbidden, Errors: []googleapi.ErrorItem{{Reason: "insufficientPermissions"}}},
			want: true,
		},
		{
			name: "wrapped missing scope message",
			err:  fmt.Errorf("list task lists: %w", &googleapi.Error{Code: http.StatusForbidden, Message: "Request had insufficient authentication scopes."}),
			want: true,
		},
		{
			name: "another forbidden error",
			err:  &googleapi.Error{Code: http.StatusForbidden, Errors: []googleapi.ErrorItem{{Reason: "rateLimitExceeded"}}},
			want: false,
		},
		{
			name: "plain error",
			err:  errors.New("boom"),
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isOptionalServiceUnavailable(tc.err); got != tc.want {
				t.Fatalf("isOptionalServiceUnavailable = %v, want %v", got, tc.want)
			}
		})
	}
}
