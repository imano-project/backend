package httpserver

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

func TestShutdownDuringStartup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	stopped := false
	err := runHTTP(ctx, func() { stopped = true }, New(), "127.0.0.1:0", time.Second)
	if err != nil || !stopped {
		t.Fatalf("stop called = %v, error = %v", stopped, err)
	}
}

func TestStartupError(t *testing.T) {
	if err := runHTTP(context.Background(), func() {}, New(), "invalid-address", time.Second); err == nil {
		t.Fatal("expected listener error")
	}
}

func TestShutdownTimeoutClosesActiveConnection(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	e := New()
	e.Listener = l
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	disconnected := make(chan struct{})
	e.GET("/wait", func(c echo.Context) error {
		cancel()
		<-c.Request().Context().Done()
		close(disconnected)
		return nil
	})
	done := make(chan error, 1)
	go func() { done <- runHTTP(ctx, cancel, e, l.Addr().String(), 50*time.Millisecond) }()
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://" + l.Addr().String() + "/wait")
	if err == nil {
		res.Body.Close()
		t.Fatal("expected connection to close")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("client timed out before forced close")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected shutdown timeout, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("server did not exit")
	}
	select {
	case <-disconnected:
	case <-time.After(time.Second):
		t.Fatal("active connection was not closed")
	}
}
