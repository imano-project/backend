// Package handler owns the app HTTP interface. Business routes are not implemented.
package handler

import (
	"github.com/imano-project/backend/internal/platform/httpserver"
	"github.com/labstack/echo/v4"
)

func New() *echo.Echo { return httpserver.New() }
