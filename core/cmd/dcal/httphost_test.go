package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	auth_handler "github.com/duxlabs-dev/dux-calendar/core/api/auth"
	"github.com/duxlabs-dev/dux-calendar/core/config"
	"github.com/duxlabs-dev/dux-calendar/core/internal/calendar"
	"github.com/duxlabs-dev/dux-calendar/core/repo"
)

func TestHTTPRouterRejectsNamedHosts(t *testing.T) {
	client, err := repo.OpenMemory(context.Background())
	require.NoError(t, err)
	r := repo.New(client)
	t.Cleanup(func() { _ = r.Close() })
	router := newHTTPRouter(&config.Config{}, r, calendar.NewRegistry(), nil, auth_handler.NewCallbackBroker())

	for _, tc := range []struct {
		host string
		want int
	}{
		{"127.0.0.1:41873", http.StatusOK},
		{"localhost:41873", http.StatusOK},
		{"LOCALHOST", http.StatusOK},
		{"[::1]:41873", http.StatusOK},
		{"192.168.1.20:8080", http.StatusOK},
		{"rebind.example.com:41873", http.StatusForbidden},
		{"localhost.example.com:41873", http.StatusForbidden},
		{"", http.StatusForbidden},
	} {
		t.Run(tc.host, func(t *testing.T) {
			for _, path := range []string{"/health", "/v1/events", "/docs"} {
				req := httptest.NewRequest(http.MethodGet, path, nil)
				req.Host = tc.host
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)

				assert.Equal(t, tc.want, rec.Code, path)
			}
		})
	}
}
