package main

import (
	"log"

	"github.com/imano-project/backend/internal/history/handler"
	"github.com/imano-project/backend/internal/platform/config"
	"github.com/imano-project/backend/internal/platform/httpserver"
)

func main() {
	if err := httpserver.Run(handler.New(), config.Load().HTTPAddress); err != nil {
		log.Fatal(err)
	}
}
