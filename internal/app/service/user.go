package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/imano-project/backend/internal/app/model"
)

type AnonymousUsers interface {
	Create(ctx context.Context, user model.User, tokenHash string) error
}

type Registration struct {
	users AnonymousUsers
}

func NewRegistration(users AnonymousUsers) *Registration {
	return &Registration{users: users}
}

// Register creates a new user and issues a bearer token whose hash is stored with the registration.
func (s *Registration) Register(ctx context.Context) (model.User, string, error) {
	token := rand.Text()
	now := time.Now().UTC()
	user := model.User{ID: rand.Text(), CreatedAt: now, UpdatedAt: now}
	if err := s.users.Create(ctx, user, hashToken(token)); err != nil {
		return model.User{}, "", err
	}
	return user, token, nil
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}
