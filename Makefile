APP := Apace
GO ?= go
PNPM ?= pnpm
FRONTEND_DIR := frontend
COMPOSE ?= docker compose

BIN_EXT :=
ifeq ($(OS),Windows_NT)
BIN_EXT := .exe
endif

.PHONY: install dev frontend test test-race vet build-desktop openapi verify docker-build docker-up docker-down docker-logs docker-verify

install:
	$(PNPM) --dir $(FRONTEND_DIR) install

dev:
	$(PNPM) --dir $(FRONTEND_DIR) dev

frontend:
	$(PNPM) --dir $(FRONTEND_DIR) build

test: frontend
	$(GO) test ./...
	$(PNPM) --dir $(FRONTEND_DIR) test

test-race: frontend
	$(GO) test -race ./...

vet: frontend
	$(GO) vet ./...

build-desktop: frontend
	mkdir -p bin
	$(GO) build -trimpath -o bin/apace-desktop$(BIN_EXT) ./cmd/apace-desktop

openapi:
	npx --yes @redocly/cli@latest lint api/openapi.yaml

verify: test test-race vet

docker-build:
	$(COMPOSE) build

docker-up:
	$(COMPOSE) up --build -d

docker-down:
	$(COMPOSE) down

docker-logs:
	$(COMPOSE) logs -f app

docker-verify:
	$(COMPOSE) config --quiet

