package handler_test

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRegisterContract(t *testing.T) {
	t.Run("created", func(t *testing.T) {
		type createdUser struct {
			ID        string `json:"id"`
			Token     string `json:"token"`
			CreatedAt string `json:"createdAt"`
		}
		var first, second createdUser
		for _, result := range []*createdUser{&first, &second} {
			requestRegistration(t, "TEST_REGISTER_BASE_URL", http.StatusCreated, result)
			if strings.TrimSpace(result.ID) == "" || strings.TrimSpace(result.Token) == "" {
				t.Fatal("expected non-empty id and token")
			}
			if _, err := time.Parse(time.RFC3339Nano, result.CreatedAt); err != nil {
				t.Fatal("expected createdAt in date-time format with a timezone")
			}
		}

		if first.ID == second.ID {
			t.Error("expected a distinct user ID for each registration")
		}
		if first.Token == second.Token {
			t.Error("expected a distinct authentication token for each registration")
		}
	})

	t.Run("internal server error", func(t *testing.T) {
		// Point this at a test server configured to fail user creation or token issuance.
		var result struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		requestRegistration(t, "TEST_REGISTER_FAILURE_BASE_URL", http.StatusInternalServerError, &result)
		if result.Error != "INTERNAL_SERVER_ERROR" {
			t.Error("expected error code INTERNAL_SERVER_ERROR")
		}
		if strings.TrimSpace(result.Message) == "" {
			t.Error("expected a non-empty error message")
		}
	})
}

func requestRegistration(t *testing.T, endpointEnv string, wantStatus int, result any) {
	t.Helper()
	baseURL := strings.TrimSpace(os.Getenv(endpointEnv))
	if baseURL == "" {
		t.Skipf("set %s to run the registration contract test", endpointEnv)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, strings.TrimRight(baseURL, "/")+"/app/auth/register", nil)
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /app/auth/register returned %d, want %d", resp.StatusCode, wantStatus)
	}
	mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		t.Fatalf("expected application/json, got %q", resp.Header.Get("Content-Type"))
	}
	decoder := json.NewDecoder(resp.Body)
	if err := decoder.Decode(result); err != nil {
		t.Fatal("response does not match the expected JSON schema")
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		t.Fatal("expected exactly one JSON value in the response")
	}
}
