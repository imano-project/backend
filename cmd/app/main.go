package main

import (
	"context"
	"log"
	"os"

	"github.com/imano-project/backend/internal/app/handler"
	"github.com/imano-project/backend/internal/app/repository"
	"github.com/imano-project/backend/internal/app/service"
	platformaws "github.com/imano-project/backend/internal/platform/aws"
	"github.com/imano-project/backend/internal/platform/config"
	"github.com/imano-project/backend/internal/platform/httpserver"
)

// main は設定を読み込み、開発環境向けのルートを必要に応じて登録して、アプリの HTTP サーバーを起動する。
func main() {
	cfg := config.Load()
	server := httpserver.New()

	// TODO:(App Attest / Cognito): 本番用の検証設定を読み込み、Lambda でも本番用ルートを登録する。
	// 以下のローカル用ルートは引き続き開発環境でのみ有効にする。
	if os.Getenv("LOCAL_ANONYMOUS_REGISTRATION") == "true" && os.Getenv("AWS_LAMBDA_RUNTIME_API") == "" {
		if cfg.DynamoDBEndpoint == "" {
			log.Fatal("LOCAL_ANONYMOUS_REGISTRATION requires DYNAMODB_ENDPOINT")
		}
		clients, err := platformaws.New(context.Background(), cfg)
		if err != nil {
			log.Fatal(err)
		}
		users := repository.NewAnonymousUsers(clients.DynamoDB, cfg.AppTable, cfg.UsersTable)
		handler.RegisterLocalRoutes(server, service.NewRegistration(users))
		calendarRepo := repository.NewCalendar(users, cfg.UserGoogleAccountsTable)
		calendar := service.NewCalendar(calendarRepo, cfg.GoogleClientID, cfg.GoogleRedirectURI, cfg.GoogleClientSecret, cfg.GoogleTokenKey)
		handler.RegisterCalendarRoutes(server, calendar)
	}

	if err := httpserver.Run(server, cfg.HTTPAddress); err != nil {
		log.Fatal(err)
	}
}
