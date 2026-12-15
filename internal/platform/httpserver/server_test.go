package httpserver

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestServerLogsInternalError(t *testing.T) {
	const cause = "database write failed"
	const queryValue = "private-query-value"
	server := New()
	var logs bytes.Buffer
	server.Logger.SetOutput(&logs)
	server.POST("/register", func(c echo.Context) error {
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(errors.New(cause))
	})

	request := httptest.NewRequest(http.MethodPost, "/register?value="+queryValue, nil)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if strings.Contains(response.Body.String(), cause) {
		t.Fatal("response contains the internal error")
	}
	for _, want := range []string{"status=500", "path=/register", cause} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("server log missing %q: %s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), queryValue) {
		t.Fatal("server log contains the query value")
	}
}
