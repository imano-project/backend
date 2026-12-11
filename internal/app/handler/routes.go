package handler

import (
	"github.com/imano-project/backend/internal/app/service"
	"github.com/labstack/echo/v4"
)

// RegisterLocalRoutes は開発環境向けの匿名ユーザー登録ルートを登録する。
func RegisterLocalRoutes(e *echo.Echo, registration *service.Registration) {
	e.POST("/v1/users/anonymous", registerAnonymous(registration))
}
