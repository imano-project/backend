package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/imano-project/backend/internal/app/model"
)

var ErrUnauthorized = errors.New("unauthorized")

const calendarScope = "https://www.googleapis.com/auth/calendar.events"

type CalendarStore interface {
	ConsumeCalendarState(ctx context.Context, state, userID string) (string, error)
	SaveGoogleAccount(context.Context, model.UserGoogleAccount) (time.Time, error)
	UserIDByTokenHash(context.Context, string) (string, error)
	SaveCalendarState(ctx context.Context, state, userID, verifier string, expiresAt time.Time) error
}

type Calendar struct {
	store                 CalendarStore
	clientID, redirectURI string
	secret, key           string
}

func NewCalendar(store CalendarStore, clientID, redirectURI, secret, key string) *Calendar {
	return &Calendar{store: store, clientID: clientID, redirectURI: redirectURI, secret: secret, key: key}
}

func (s *Calendar) userID(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", ErrUnauthorized
	}
	userID, err := s.store.UserIDByTokenHash(ctx, hashToken(token))
	if err != nil {
		return "", err
	}
	if userID == "" {
		return "", ErrUnauthorized
	}

	return userID, nil
}

func (s *Calendar) AuthURL(ctx context.Context, token string) (string, error) {
	userID, err := s.userID(ctx, token)
	if err != nil {
		return "", err
	}
	if _, err := s.validateConfig(); err != nil {
		return "", err
	}

	state := rand.Text()
	var random [32]byte
	rand.Read(random[:])
	verifier := base64.RawURLEncoding.EncodeToString(random[:])
	challenge := sha256.Sum256([]byte(verifier))
	if err := s.store.SaveCalendarState(ctx, state, userID, verifier, time.Now().Add(10*time.Minute)); err != nil {
		return "", err
	}
	params := url.Values{
		"client_id":             {s.clientID},
		"redirect_uri":          {s.redirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid " + calendarScope},
		"access_type":           {"offline"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"prompt":                {"consent"},
		"state":                 {state},
	}
	return "https://accounts.google.com/o/oauth2/v2/auth?" + params.Encode(), nil
}

func (s *Calendar) validateConfig() ([]byte, error) {
	if strings.TrimSpace(s.clientID) == "" || strings.TrimSpace(s.secret) == "" {
		return nil, ErrCalendarConfig
	}
	redirect, err := url.Parse(s.redirectURI)
	if err != nil || redirect.Hostname() == "" || redirect.User != nil || strings.Contains(s.redirectURI, "#") {
		return nil, ErrCalendarConfig
	}
	local := redirect.Hostname() == "localhost" || redirect.Hostname() == "127.0.0.1"
	if redirect.Scheme != "https" && !(local && redirect.Scheme == "http") {
		return nil, ErrCalendarConfig
	}
	key, err := base64.StdEncoding.Strict().DecodeString(s.key)
	if err != nil || len(key) != 32 {
		return nil, ErrCalendarConfig
	}
	return key, nil
}
