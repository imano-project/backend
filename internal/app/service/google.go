package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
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
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(dst) != nil {
		return ErrGoogle
	}
	return nil
}

func (s *Calendar) Complete(ctx context.Context, state, code, oauthError string) error {
	if state == "" || (code == "" && oauthError == "") {
		return ErrCalendarState
	}
	id, err := s.store.ConsumeCalendarState(ctx, state)
	if err != nil {
		return err
	}
	if id == "" {
		return ErrCalendarState
	}
	if oauthError == "access_denied" {
		return ErrCalendarDenied
	}
	if oauthError != "" {
		return ErrGoogle
	}
	key, err := base64.StdEncoding.DecodeString(s.key)
	if err != nil || len(key) != 32 || s.secret == "" {
		return ErrCalendarConfig
	}

	form := url.Values{
		"client_id": {s.clientID}, "client_secret": {s.secret}, "redirect_uri": {s.redirectURI},
		"grant_type": {"authorization_code"}, "code": {code},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Scope   string `json:"scope"`
	}
	if err := googleJSON(req, &token); err != nil {
		return err
	}
	if !slices.Contains(strings.Fields(token.Scope), calendarScope) {
		return ErrCalendarDenied
	}
	if token.Access == "" || token.Refresh == "" {
		return ErrGoogle
	}

	req, err = http.NewRequestWithContext(ctx, http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token.Access)
	var profile struct {
		Sub  string `json:"sub"`
		Name string `json:"name"`
	}
	if err := googleJSON(req, &profile); err != nil {
		return err
	}
	if profile.Sub == "" {
		return ErrGoogle
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return err
	}
	// 暗号文を別のユーザーや Google アカウントに移しても復号できないようにする。
	encrypted := gcm.Seal(nil, nil, []byte(token.Refresh), []byte(id+"\x00"+profile.Sub))
	now := time.Now().UTC()
	return s.store.SaveGoogleAccount(ctx, model.UserGoogleAccount{
		UserID: id, GoogleSub: profile.Sub, DisplayName: profile.Name, RefreshToken: encrypted, ConnectedAt: now, UpdatedAt: now,
	})
}
