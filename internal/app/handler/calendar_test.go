package handler_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/imano-project/backend/internal/app/handler"
	"github.com/imano-project/backend/internal/app/service"
	"github.com/labstack/echo/v4"
)

var testKey = base64.StdEncoding.EncodeToString(make([]byte, 32))

type calendarStore struct {
	states map[string]bool
	service.CalendarStore
	state, owner, verifier string
	expires                time.Time
	fail                   bool
}

func (s *calendarStore) UserIDByTokenHash(_ context.Context, hash string) (string, error) {
	if hash == fmt.Sprintf("%x", sha256.Sum256([]byte("valid"))) {
		return "user", nil
	}
	return "", nil
}

func (s *calendarStore) SaveCalendarState(_ context.Context, state, id, verifier string, expires time.Time) error {
	if s.fail {
		return errors.New("internal storage error")
	}
	if s.states == nil {
		s.states = make(map[string]bool)
	}
	s.states[state] = true
	s.verifier = verifier
	s.state, s.owner, s.expires = state, id, expires
	return nil
}

func TestCalendarAuthURL(t *testing.T) {
	const redirect = "http://localhost:8080/app/calendar/callback"
	for _, tc := range []struct {
		name, auth, client string
		fail               bool
		status             int
	}{
		{"success", "Bearer valid", "client", false, 200},
		{"missing", "", "client", false, 401},
		{"wrong scheme", "Basic valid", "client", false, 401},
		{"invalid", "Bearer unknown", "client", false, 401},
		{"unconfigured", "Bearer valid", "", false, 500},
		{"storage failure", "Bearer valid", "client", true, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &calendarStore{fail: tc.fail}
			server := echo.New()
			handler.RegisterCalendarRoutes(server, service.NewCalendar(store, tc.client, redirect, "secret", testKey))
			req := httptest.NewRequest(http.MethodGet, "/app/calendar/auth-url", nil)
			req.Header.Set("Authorization", tc.auth)
			rec := httptest.NewRecorder()
			start := time.Now()
			server.ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("response: %d %v %s", rec.Code, rec.Header(), rec.Body)
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tc.status != 200 {
				code, msg := "UNAUTHORIZED", "認証に失敗しました"
				if tc.status == 500 {
					code, msg = "INTERNAL_SERVER_ERROR", "認証URLの生成に失敗しました"
				}
				if len(body) != 2 || body["error"] != code || body["message"] != msg || store.state != "" {
					t.Fatalf("unexpected error response: %v", body)
				}
				return
			}
			u, err := url.Parse(body["authUrl"])
			if err != nil || len(body) != 1 || u.Scheme != "https" || u.Host != "accounts.google.com" || u.Path != "/o/oauth2/v2/auth" {
				t.Fatalf("invalid URL: %v", body)
			}
			if store.owner != "user" || store.state == "" || store.expires.Before(start.Add(10*time.Minute)) || store.expires.After(time.Now().Add(10*time.Minute)) {
				t.Fatal("invalid saved state")
			}
			challenge := sha256.Sum256([]byte(store.verifier))
			if rec.Header().Get("Set-Cookie") != "" || len(store.verifier) < 43 || u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("code_challenge") != base64.RawURLEncoding.EncodeToString(challenge[:]) {
				t.Fatal("unexpected cookie or invalid PKCE challenge")
			}
			for key, want := range map[string]string{"client_id": "client", "redirect_uri": redirect, "state": store.state, "response_type": "code", "access_type": "offline", "prompt": "consent", "scope": "openid https://www.googleapis.com/auth/calendar.events"} {
				if got := u.Query().Get(key); got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}
		})
	}
}

func (s *calendarStore) ConsumeCalendarState(_ context.Context, state, id string) (string, error) {
	if !s.states[state] || id != s.owner {
		return "", nil
	}
	delete(s.states, state)
	return s.verifier, nil
}

func TestCalendarCallback(t *testing.T) {
	server := echo.New()
	store := &calendarStore{states: map[string]bool{"pending": true}, owner: "other"}
	handler.RegisterCalendarRoutes(server, service.NewCalendar(store, "client", "https://example.com/oauth", "secret", testKey))
	const body = `{"state":"pending","code":"code"}`
	for _, tc := range []struct {
		auth, body string
		status     int
	}{
		{"", body, 401}, {"Bearer invalid", body, 401}, {"Bearer valid", "{", 400}, {"Bearer valid", `{"state":"pending"}`, 400}, {"Bearer valid", body, 400},
	} {
		req := httptest.NewRequest("POST", "/app/calendar/callback", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", tc.auth)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != tc.status || !store.states["pending"] || !json.Valid(rec.Body.Bytes()) || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected response %d %s", rec.Code, rec.Body)
		}
	}
}

func TestInvalidCalendarConfig(t *testing.T) {
	for _, tc := range []struct{ name, secret, key string }{
		{"blank secret", " ", testKey}, {"empty key", "secret", ""}, {"bad encoding", "secret", "!!!"}, {"bad length", "secret", "YQ=="},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &calendarStore{states: map[string]bool{"pending": true}}
			calendar := service.NewCalendar(store, "id", "http://localhost/callback", tc.secret, tc.key)
			if _, err := calendar.AuthURL(context.Background(), "valid"); !errors.Is(err, service.ErrCalendarConfig) || store.state != "" {
				t.Fatal("invalid config allowed authentication")
			}
			if _, err := calendar.Complete(context.Background(), "valid", "pending", "code"); !errors.Is(err, service.ErrCalendarConfig) || !store.states["pending"] {
				t.Fatal("invalid config consumed state")
			}
		})
	}
}
