package microsoft

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cal "github.com/duxlabs-dev/dux-calendar/core/internal/calendar"
)

type graphStub func(*http.Request) (int, string)

func (s graphStub) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := s(r)
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

func TestRespondToEventResolvesGraphOccurrence(t *testing.T) {
	occurrence := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		ev        cal.Event
		pages     map[string]string
		wantPosts []string
	}{
		{
			name: "occurrence moved within the day",
			ev:   cal.Event{RemoteID: "master", RecurringID: "master", OriginalStart: occurrence},
			pages: map[string]string{"": `{"value":[
				{"id":"moved","originalStart":"2026-12-21T09:00:00Z","start":{"dateTime":"2026-12-21T11:00:00.0000000","timeZone":"UTC"}}]}`},
			wantPosts: []string{"/v1.0/me/events/moved/accept"},
		},
		{
			name: "occurrence on a later page",
			ev:   cal.Event{RemoteID: "master", RecurringID: "master", OriginalStart: occurrence},
			pages: map[string]string{
				"":  `{"@odata.nextLink":"https://graph.microsoft.com/v1.0/me/events/master/instances?page=2","value":[]}`,
				"2": `{"value":[{"id":"later","start":{"dateTime":"2026-12-21T09:00:00.0000000","timeZone":"UTC"}}]}`,
			},
			wantPosts: []string{"/v1.0/me/events/later/accept"},
		},
		{
			name:      "resolved occurrence keeps its own id",
			ev:        cal.Event{RemoteID: "instance", RecurringID: "master", OriginalStart: occurrence},
			wantPosts: []string{"/v1.0/me/events/instance/accept"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var posts []string
			stub := graphStub(func(r *http.Request) (int, string) {
				page, listed := tc.pages[r.URL.Query().Get("page")]
				switch {
				case r.Method == http.MethodPost:
					posts = append(posts, r.URL.Path)
					return http.StatusAccepted, ""
				case r.URL.Path == "/v1.0/me/events/"+tc.ev.RemoteID+"/instances" && listed:
					return http.StatusOK, page
				default:
					return http.StatusNotFound, `{"error":{"code":"ErrorItemNotFound"}}`
				}
			})
			p := &Provider{account: cal.Account{ID: "me@example.com", Kind: cal.AccountMicrosoft}, httpClient: &http.Client{Transport: stub}}

			_, err := p.RespondToEvent(context.Background(), cal.Calendar{RemoteID: "primary"}, &tc.ev, cal.ResponseAccepted)

			require.NoError(t, err)
			assert.Equal(t, tc.wantPosts, posts)
		})
	}
}
