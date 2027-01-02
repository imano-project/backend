package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/imano-project/backend/internal/app/model"
)

var (
	ErrCalendarState  = errors.New("invalid calendar state")
	ErrCalendarDenied = errors.New("calendar access denied")
	ErrCalendarConfig = errors.New("missing Google credentials or invalid encryption key")
	ErrGoogle         = errors.New("Google OAuth request failed")
)

var googleClient = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func googleJSON(req *http.Request, dst any) error {
	res, err := googleClient.Do(req)
	if err != nil {
		return ErrGoogle
	}
	defer res.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusBadRequest && req.Method == http.MethodPost {
		var failure struct {
			Error string `json:"error"`
		}
		if decoder.Decode(&failure) == nil && failure.Error == "invalid_grant" {
			return ErrCalendarState
		}
		return ErrGoogle
	}
	if res.StatusCode != http.StatusOK || decoder.Decode(dst) != nil {
		return ErrGoogle
	}
	return nil
}

type CalendarConnection struct {
	ConnectedAt time.Time
}

func (s *Calendar) Complete(ctx context.Context, bearer, state, code string) (CalendarConnection, error) {
	id, err := s.userID(ctx, bearer)
	if err != nil {
		return CalendarConnection{}, err
	}
	if strings.TrimSpace(state) == "" || strings.TrimSpace(code) == "" {
		return CalendarConnection{}, ErrCalendarState
	}
	key, err := s.validateConfig()
	if err != nil {
		return CalendarConnection{}, err
	}
	verifier, err := s.store.ConsumeCalendarState(ctx, state, id)
	if err != nil {
		return CalendarConnection{}, err
	}
	if verifier == "" {
		return CalendarConnection{}, ErrCalendarState
	}
	form := url.Values{
		"client_id": {s.clientID}, "client_secret": {s.secret}, "redirect_uri": {s.redirectURI},
		"code_verifier": {verifier},
		"grant_type":    {"authorization_code"}, "code": {code},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		return CalendarConnection{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Scope   string `json:"scope"`
	}
	if err := googleJSON(req, &token); err != nil {
		return CalendarConnection{}, err
	}
	scopes := strings.Fields(token.Scope)
	if !slices.Contains(scopes, "openid") || !slices.Contains(scopes, calendarScope) {
		return CalendarConnection{}, ErrCalendarDenied
	}
	if token.Access == "" || token.Refresh == "" {
		return CalendarConnection{}, ErrGoogle
	}

	req, err = http.NewRequestWithContext(ctx, http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo", nil)
	if err != nil {
		return CalendarConnection{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.Access)
	var identity struct {
		Sub string `json:"sub"`
	}
	if err := googleJSON(req, &identity); err != nil {
		return CalendarConnection{}, err
	}
	if identity.Sub == "" {
		return CalendarConnection{}, ErrGoogle
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return CalendarConnection{}, err
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return CalendarConnection{}, err
	}
	// 暗号文を別のユーザーや Google アカウントに移しても復号できないようにする。
	encrypted := gcm.Seal(nil, nil, []byte(token.Refresh), []byte(id+"\x00"+identity.Sub))
	now := time.Now().UTC()
	connectedAt, err := s.store.SaveGoogleAccount(ctx, model.UserGoogleAccount{
		UserID: id, GoogleSub: identity.Sub, RefreshToken: encrypted, ConnectedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return CalendarConnection{}, err
	}
	return CalendarConnection{ConnectedAt: connectedAt}, nil
}
