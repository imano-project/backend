package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/imano-project/backend/internal/app/model"
)

type googleTransport func(*http.Request) (*http.Response, error)

func (f googleTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type callbackStore struct {
	CalendarStore
	saved *model.UserGoogleAccount
}

func (s *callbackStore) ConsumeCalendarState(_ context.Context, state string) (string, error) {
	if state == "valid" {
		return "user", nil
	}
	return "", nil
}
func (s *callbackStore) SaveGoogleAccount(_ context.Context, a model.UserGoogleAccount) error {
	s.saved = &a
	return nil
}

func TestCompleteCalendar(t *testing.T) {
	key := make([]byte, 32)
	old := googleClient
	t.Cleanup(func() { googleClient = old })
	for _, tc := range []struct {
		name, state, denied, scope string
		want                       error
	}{
		{"success", "valid", "", "openid " + calendarScope, nil},
		{"read only", "valid", "", "openid https://www.googleapis.com/auth/calendar.events.readonly", ErrCalendarDenied},
		{"missing openid", "valid", "", calendarScope, ErrCalendarDenied},
		{"invalid", "bad", "", "", ErrCalendarState},
		{"cancel", "valid", "access_denied", "", ErrCalendarDenied},
		{"missing permission", "valid", "", "openid", ErrCalendarDenied},
		{"exchange failed", "valid", "", "", ErrGoogle},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &callbackStore{}
			s := NewCalendar(store, "client", "http://localhost/callback", "secret", base64.StdEncoding.EncodeToString(key))
			googleClient = &http.Client{Transport: googleTransport(func(req *http.Request) (*http.Response, error) {
				status := 200
				var body string
				switch req.URL.String() {
				case "https://oauth2.googleapis.com/token":
					if tc.denied != "" || tc.state != "valid" || req.Method != "POST" || req.FormValue("code") != "test-code" || req.FormValue("client_secret") != "secret" || req.FormValue("redirect_uri") != s.redirectURI {
						t.Fatal("unexpected exchange")
					}
					if tc.scope == "" {
						status = 400
					}
					body = `{"access_token":"access","refresh_token":"refresh","scope":"` + tc.scope + `"}`
				case "https://openidconnect.googleapis.com/v1/userinfo":
					if req.Header.Get("Authorization") != "Bearer access" {
						t.Fatal("missing access token")
					}
					body = `{"sub":"sub"}`
				default:
					t.Fatal("unexpected endpoint")
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			if err := s.Complete(context.Background(), tc.state, "test-code", tc.denied); !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
			a := store.saved
			if tc.want != nil {
				if a != nil {
					t.Fatal("saved failed link")
				}
				return
			}
			if a == nil || a.UserID != "user" || a.GoogleSub != "sub" {
				t.Fatal("wrong account")
			}
			block, _ := aes.NewCipher(key)
			gcm, _ := cipher.NewGCMWithRandomNonce(block)
			plain, err := gcm.Open(nil, nil, a.RefreshToken, []byte("user\x00sub"))
			if err != nil || string(plain) != "refresh" {
				t.Fatal("encrypted token did not round trip")
			}
		})
	}
}
