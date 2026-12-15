package handler

import (
	"net/http"
	"time"

	"github.com/imano-project/backend/internal/app/service"
	"github.com/labstack/echo/v4"
)

func registerAnonymous(registration *service.Registration) echo.HandlerFunc {
	return func(c echo.Context) error {
		c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
		user, token, err := registration.Register(c.Request().Context())
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, map[string]string{
				"error":   "INTERNAL_SERVER_ERROR",
				"message": "ユーザーの作成に失敗しました",
			}).SetInternal(err)
		}
		return c.JSON(http.StatusCreated, struct {
			ID        string    `json:"id"`
			Token     string    `json:"token"`
			CreatedAt time.Time `json:"createdAt"`
		}{ID: user.ID, Token: token, CreatedAt: user.CreatedAt})
	}
}
