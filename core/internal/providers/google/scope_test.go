package google

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	cal "github.com/duxlabs-dev/dux-calendar/core/internal/calendar"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/calendar/v3"
	"google.golang.org/api/option"
	gtasks "google.golang.org/api/tasks/v1"
)

func TestListCalendarsMissingScopeRequiresReauth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"Request had insufficient authentication scopes.","errors":[{"reason":"insufficientPermissions"}]}}`))
	}))
	defer server.Close()
	svc, err := calendar.NewService(context.Background(), option.WithHTTPClient(server.Client()), option.WithEndpoint(server.URL+"/"))
	require.NoError(t, err)
	ts, err := gtasks.NewService(context.Background(), option.WithHTTPClient(server.Client()), option.WithEndpoint(server.URL+"/"))
	require.NoError(t, err)
	q, _ := fakeQuota()
	tq, _ := fakeQuota()
	p := &Provider{svc: svc, tasksSvc: ts, quota: q, tasksQuota: tq}

	_, err = p.ListCalendars(context.Background())

	require.ErrorIs(t, err, cal.ErrReauthRequired)
}
