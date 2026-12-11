package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/imano-project/backend/internal/app/service"
	"github.com/labstack/echo/v4"
)

// registerAnonymous は開発用の認証ヘッダーを確認し、匿名登録の結果を HTTP レスポンスに変換する。
func registerAnonymous(registration *service.Registration) echo.HandlerFunc {
	return func(c echo.Context) error {
		// TODO:(App Attest): 本番用ハンドラーでは固定ヘッダーの代わりに、
		// サーバーが発行したチャレンジと照合して App Attest の証明を検証する。
		if c.Request().Header.Get("X-Local-App-Attest") != "valid" {
			return echo.NewHTTPError(http.StatusForbidden, "app attestation rejected")
		}
		// TODO:(Cognito): 認証が必要なルートでは Bearer を Cognito のアクセストークンとして検証し、
		// 検証済みの sub に紐づくアプリ内ユーザーを取得する。ここで受け取る値は端末識別用。
		scheme, token, _ := strings.Cut(c.Request().Header.Get(echo.HeaderAuthorization), " ")
		if !strings.EqualFold(scheme, "Bearer") {
			return echo.NewHTTPError(http.StatusUnauthorized, "installation token required")
		}

		userID, err := registration.Register(c.Request().Context(), token)
		if errors.Is(err, service.ErrInvalidInstallationToken) {
			return echo.NewHTTPError(http.StatusUnauthorized, err.Error())
		}
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
		}
		c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
		return c.JSON(http.StatusOK, struct {
			UserID string `json:"user_id"`
		}{UserID: userID})
	}
}
