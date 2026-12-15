package handler_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/imano-project/backend/internal/app/handler"
	"github.com/imano-project/backend/internal/app/model"
	"github.com/imano-project/backend/internal/app/service"
	"github.com/imano-project/backend/internal/platform/httpserver"
)

type registrationStore func(context.Context, model.User, string) error

func (store registrationStore) Create(ctx context.Context, user model.User, tokenHash string) error {
	return store(ctx, user, tokenHash)
}

func TestRegisterContract(t *testing.T) {
	t.Run("creates a new user on each unauthenticated request", func(t *testing.T) {
		var storedUser model.User
		var storedHash string
		store := registrationStore(func(_ context.Context, user model.User, hash string) error {
			storedUser, storedHash = user, hash
			return nil
		})
		server := httpserver.New()
		handler.RegisterLocalRoutes(server, service.NewRegistration(store))

		type createdUser struct {
			ID        string `json:"id"`
			Token     string `json:"token"`
			CreatedAt string `json:"createdAt"`
		}
		var first, second createdUser
		for _, result := range []*createdUser{&first, &second} {
			response := httptest.NewRecorder()
			server.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/app/auth/register", nil))
			checkRegistrationResponse(t, response, http.StatusCreated, result)
			if result.ID == "" || result.Token == "" || result.ID != storedUser.ID {
				t.Fatal("expected the stored user ID and a non-empty token")
			}
			createdAt, err := time.Parse(time.RFC3339Nano, result.CreatedAt)
			if err != nil || !createdAt.Equal(storedUser.CreatedAt) {
				t.Fatalf("createdAt = %q, want %s", result.CreatedAt, storedUser.CreatedAt)
			}
			hash := sha256.Sum256([]byte(result.Token))
			if storedHash != hex.EncodeToString(hash[:]) {
				t.Fatal("expected the store to receive the token hash")
			}
		}
		if first.ID == second.ID || first.Token == second.Token {
			t.Fatal("expected a distinct ID and token for each registration")
		}
	})

	t.Run("returns the documented error without internal details", func(t *testing.T) {
		const cause = "database write failed"
		store := registrationStore(func(context.Context, model.User, string) error {
			return errors.New(cause)
		})
		server := httpserver.New()
		handler.RegisterLocalRoutes(server, service.NewRegistration(store))
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/app/auth/register", nil))

		var result struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		checkRegistrationResponse(t, response, http.StatusInternalServerError, &result)
		if result.Error != "INTERNAL_SERVER_ERROR" || result.Message == "" || strings.Contains(response.Body.String(), cause) {
			t.Fatal("expected a public error code and message without internal details")
		}
	})
}

func checkRegistrationResponse(t *testing.T, response *httptest.ResponseRecorder, status int, destination any) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status = %d, want %d", response.Code, status)
	}
	if !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatal("expected JSON response")
	}
	if err := json.Unmarshal(response.Body.Bytes(), destination); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
}
