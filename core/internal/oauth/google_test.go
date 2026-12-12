package oauth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/oauth2"
)

func TestCheckGoogleCalendarAccess(t *testing.T) {
	const (
		signIn   = "openid https://www.googleapis.com/auth/userinfo.email"
		calendar = "https://www.googleapis.com/auth/calendar.events https://www.googleapis.com/auth/calendar.calendarlist.readonly"
	)

	for _, tc := range []struct {
		name    string
		granted string
		wantErr error
	}{
		{"calendar granted, tasks declined", signIn + " " + calendar, nil},
		{"nothing checked", signIn, ErrGoogleCalendarAccessMissing},
		{"response without a scope field", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tok := (&oauth2.Token{}).WithExtra(map[string]any{"scope": tc.granted})

			assert.ErrorIs(t, CheckGoogleCalendarAccess(tok), tc.wantErr)
		})
	}
}
