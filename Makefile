GO ?= go
DOCKER_COMPOSE ?= docker compose
COMPOSE_FILE ?= deploy/compose/docker-compose.yml

GO_FILES := $(shell find . -type f -name '*.go' -not -path './vendor/*')

.PHONY: build test race lint fmt hooks cover bench up down check-migrations

build:
	$(GO) build ./...

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

lint:
	$(GO) vet ./...
	golangci-lint run ./...

fmt:
	gofmt -w $(GO_FILES)

hooks:
	git config core.hooksPath .githooks

cover:
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out

bench:
	$(GO) test -run='^$$' -bench=. -benchmem ./...

check-migrations:
	sh scripts/check-migrations.sh

up:
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) up -d

down:
	$(DOCKER_COMPOSE) -f $(COMPOSE_FILE) down
