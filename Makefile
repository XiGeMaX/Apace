APP := Apace
GO ?= go
PNPM ?= pnpm
FRONTEND_DIR := frontend

BIN_EXT :=
ifeq ($(OS),Windows_NT)
BIN_EXT := .exe
endif

.PHONY: install dev frontend test test-race vet build-headless build-desktop openapi verify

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

build-headless:
	mkdir -p bin
	$(GO) build -trimpath -o bin/apace-headless$(BIN_EXT) ./cmd/apace-headless

build-desktop: frontend
	mkdir -p bin
	$(GO) build -trimpath -o bin/apace-desktop$(BIN_EXT) ./cmd/apace-desktop

openapi:
	npx --yes @redocly/cli@latest lint api/openapi.yaml

verify: test test-race vet

