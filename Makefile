.DEFAULT_GOAL := help

COMPOSE := docker compose --env-file .env -f docker/compose.yaml
LAMBDA_PLATFORM ?= linux/arm64
LAMBDA_IMAGES := lambda-app lambda-history lambda-analyzer

.PHONY: help setup up start ps init init-logs logs health stop down down-volumes test vet lambda-build $(LAMBDA_IMAGES)

help:
	@printf '%s\n' \
		'make up            Build and start the local environment' \
		'make setup         Create .env from .env.example if missing' \
		'make start         Start without forcing a rebuild' \
		'make ps            Show all containers, including local-init' \
		'make init          Run local initialization again' \
		'make init-logs     Show local-init logs' \
		'make logs          Follow app, history, and analyzer logs' \
		'make health        Check app and history health endpoints' \
		'make stop          Stop the local environment' \
		'make down          Remove containers and networks, keeping data' \
		'make down-volumes  Remove containers, networks, and local data' \
		'make test vet      Run Go tests and vet' \
		'make lambda-build  Build all three Lambda images'

setup:
	@test -e .env || cp -n .env.example .env

up: setup
	$(COMPOSE) up -d --build

start: setup
	$(COMPOSE) up -d

ps:
	$(COMPOSE) ps -a

init:
	$(COMPOSE) run --rm local-init

init-logs:
	$(COMPOSE) logs local-init

logs:
	$(COMPOSE) logs -f app history analyzer

health:
	@address=$$($(COMPOSE) port app 8080) && curl -fsS "http://$$address/healthz"
	@address=$$($(COMPOSE) port history 8080) && curl -fsS "http://$$address/healthz"

stop:
	$(COMPOSE) stop

down:
	$(COMPOSE) down

down-volumes:
	$(COMPOSE) down -v

test:
	go test ./...

vet:
	go vet ./...

lambda-build: $(LAMBDA_IMAGES)

$(LAMBDA_IMAGES): lambda-%:
	docker build --platform $(LAMBDA_PLATFORM) --build-arg SERVICE=$* -t imano-$* .
