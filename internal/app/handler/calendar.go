package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/imano-project/backend/internal/app/service"
	"github.com/labstack/echo/v4"
)

func bearerToken(c echo.Context) string {
	fields := strings.Fields(c.Request().Header.Get(echo.HeaderAuthorization))
	if len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
		return fields[1]
	}
	return ""
}

func calendarError(status int, code, message string) *echo.HTTPError {
	return echo.NewHTTPError(status, map[string]string{"error": code, "message": message})
}

func calendarAuthURL(calendar *service.Calendar) echo.HandlerFunc {
	return func(c echo.Context) error {
		c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
		authURL, err := calendar.AuthURL(c.Request().Context(), bearerToken(c))
		if errors.Is(err, service.ErrUnauthorized) {
			return calendarError(401, "UNAUTHORIZED", "認証に失敗しました")
		}
		if err != nil {
			return calendarError(500, "INTERNAL_SERVER_ERROR", "認証URLの生成に失敗しました").SetInternal(err)
		}
		return c.JSON(http.StatusOK, struct {
			AuthURL string `json:"authUrl"`
		}{authURL})
	}
}

type calendarCompleter interface {
	Complete(ctx context.Context, bearer, state, code string) (service.CalendarConnection, error)
}

func calendarCallback(calendar calendarCompleter) echo.HandlerFunc {
	return func(c echo.Context) error {
		c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
		token := bearerToken(c)
		if token == "" {
			return calendarError(401, "UNAUTHORIZED", "認証に失敗しました")
		}
		var body struct {
			Code  string `json:"code"`
			State string `json:"state"`
		}
		req := c.Request()
		decoder := json.NewDecoder(http.MaxBytesReader(c.Response(), req.Body, 16384))
		if err := decoder.Decode(&body); err != nil || decoder.Decode(new(any)) != io.EOF {
			return calendarError(400, "BAD_REQUEST", "認可コードまたはstateが無効です")
		}
		connection, err := calendar.Complete(req.Context(), token, body.State, body.Code)
		switch {
		case err == nil:
			return c.JSON(http.StatusOK, struct {
				Connected   bool      `json:"connected"`
				ConnectedAt time.Time `json:"connectedAt"`
			}{true, connection.ConnectedAt})
		case errors.Is(err, service.ErrUnauthorized):
			return calendarError(401, "UNAUTHORIZED", "認証に失敗しました")
		case errors.Is(err, service.ErrCalendarState):
			return calendarError(400, "BAD_REQUEST", "認可コードまたはstateが無効です")
		case errors.Is(err, service.ErrGoogle), errors.Is(err, service.ErrCalendarDenied):
			return calendarError(502, "GOOGLE_AUTH_ERROR", "Googleアカウントとの連携に失敗しました")
		default:
			return calendarError(500, "INTERNAL_SERVER_ERROR", "Googleアカウントの連携情報の保存に失敗しました").SetInternal(err)
		}
	}
}
