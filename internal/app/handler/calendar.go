package handler

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/imano-project/backend/internal/app/service"
	"github.com/labstack/echo/v4"
)

func calendarAuthURL(calendar *service.Calendar) echo.HandlerFunc {
	return func(c echo.Context) error {
		c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
		fields := strings.Fields(c.Request().Header.Get(echo.HeaderAuthorization))
		var token string
		if len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
			token = fields[1]
		}
		authURL, err := calendar.AuthURL(c.Request().Context(), token)
		if errors.Is(err, service.ErrUnauthorized) {
			return echo.NewHTTPError(http.StatusUnauthorized, map[string]string{
				"error": "UNAUTHORIZED", "message": "認証に失敗しました",
			})
		}
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, map[string]string{
				"error": "INTERNAL_SERVER_ERROR", "message": "認証URLの生成に失敗しました",
			}).SetInternal(err)
		}
		u, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		c.SetCookie(&http.Cookie{Name: "calendar_state", Value: u.Query().Get("state"), Path: "/app/calendar/callback", HttpOnly: true, Secure: strings.HasPrefix(u.Query().Get("redirect_uri"), "https://"), SameSite: http.SameSiteLaxMode, MaxAge: 600})
		return c.JSON(http.StatusOK, struct {
			AuthURL string `json:"authUrl"`
		}{AuthURL: authURL})
	}
}

func calendarCallback(calendar *service.Calendar) echo.HandlerFunc {
	return func(c echo.Context) error {
		h := c.Response().Header()
		h.Set(echo.HeaderCacheControl, "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		state := c.QueryParam("state")
		cookie, err := c.Cookie("calendar_state")
		if err != nil || cookie.Value != state || state == "" {
			return c.String(http.StatusBadRequest, "認証を開始したブラウザで、もう一度連携してください。")
		}
		c.SetCookie(&http.Cookie{Name: "calendar_state", Path: "/app/calendar/callback", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: c.IsTLS()})
		err = calendar.Complete(c.Request().Context(), state, c.QueryParam("code"), c.QueryParam("error"))
		switch {
		case err == nil:
			return c.String(http.StatusOK, "Googleカレンダーとの連携が完了しました。この画面を閉じてください。")
		case errors.Is(err, service.ErrCalendarState):
			return c.String(http.StatusBadRequest, "認証が無効または期限切れです。もう一度連携してください。")
		case errors.Is(err, service.ErrCalendarDenied):
			return c.String(http.StatusForbidden, "カレンダーへのアクセスが許可されませんでした。")
		case errors.Is(err, service.ErrGoogle):
			return c.String(http.StatusBadGateway, "Google認証に失敗しました。もう一度連携してください。")
		case errors.Is(err, service.ErrCalendarConfig):
			return c.String(http.StatusInternalServerError, "Google連携の設定が不足しています。")
		default:
			return c.String(http.StatusInternalServerError, "カレンダー連携情報を保存できませんでした。")
		}
	}
}
