package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/imano-project/backend/internal/app/service"
	"github.com/labstack/echo/v4"
)

type successfulCallback struct{ t *testing.T }

func (s successfulCallback) Complete(_ context.Context, bearer, state, code string) (service.CalendarConnection, error) {
	if bearer != "app-token" || state != "expected-state" || code != "google-code" {
		s.t.Fatal("incorrect callback parameters")
	}
	return service.CalendarConnection{ConnectedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}, nil
}

func TestCallbackWithoutCookie(t *testing.T) {
	server := echo.New()
	server.POST("/app/calendar/callback", calendarCallback(successfulCallback{t}))
	req := httptest.NewRequest(http.MethodPost, "/app/calendar/callback", strings.NewReader(`{"state":"expected-state","code":"google-code"}`))
	req.Header.Set("Authorization", "Bearer app-token")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	var body map[string]any
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &body) != nil || len(body) != 2 || body["connected"] != true || body["connectedAt"] != "2026-01-02T03:04:05Z" || rec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("unexpected response %d %s", rec.Code, rec.Body)
	}
}
