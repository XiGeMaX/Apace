APP := Apace
GO ?= go
PNPM ?= pnpm
FRONTEND_DIR := frontend
COMPOSE ?= docker compose
VERSION ?= $(shell tr -d '[:space:]' < VERSION)
COMMIT ?= $(shell git rev-parse --short=12 HEAD 2>/dev/null || printf unknown)
BUILD_DATE ?= $(shell git log -1 --format=%cI 2>/dev/null || printf unknown)
VERSION_PKG := github.com/xigemax/apace/internal/version
LDFLAGS := -s -w \
	-X $(VERSION_PKG).Version=$(VERSION) \
	-X $(VERSION_PKG).Commit=$(COMMIT) \
	-X $(VERSION_PKG).Date=$(BUILD_DATE)

BIN_EXT :=
ifeq ($(OS),Windows_NT)
BIN_EXT := .exe
DESKTOP_LDFLAGS := $(LDFLAGS) -H windowsgui
else
DESKTOP_LDFLAGS := $(LDFLAGS)
endif

.PHONY: install dev frontend logo test test-race test-fnos check-isolation vet build-desktop build-web package-release openapi verify docker-build docker-up docker-down docker-logs docker-verify

install:
	$(PNPM) --dir $(FRONTEND_DIR) install

dev:
	$(PNPM) --dir $(FRONTEND_DIR) dev

frontend:
	$(PNPM) --dir $(FRONTEND_DIR) build

logo:
	node brand/logo/scripts/export-logos.mjs
	./brand/logo/scripts/generate-windows-resources.sh

test: frontend
	$(GO) test ./...
	$(PNPM) --dir $(FRONTEND_DIR) test

test-race: frontend
	$(GO) test -race ./...

test-fnos: frontend
	$(GO) test -tags fnos ./internal/fnos ./internal/webui ./cmd/apace-fnos
	$(GO) vet -tags fnos ./internal/fnos ./internal/webui ./cmd/apace-fnos

check-isolation: frontend
	bash .github/scripts/check-platform-isolation.sh all

vet: frontend
	$(GO) vet ./...

build-desktop: frontend
	mkdir -p bin
	$(GO) build -tags production -trimpath -buildvcs=false \
		-ldflags "$(DESKTOP_LDFLAGS)" \
		-o bin/apace-desktop$(BIN_EXT) ./cmd/apace-desktop

build-web: frontend
	mkdir -p bin
	CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=false \
		-ldflags "$(LDFLAGS)" \
		-o bin/apace-web$(BIN_EXT) ./cmd/apace-web

package-release: frontend
	VERSION="$(VERSION)" COMMIT="$(COMMIT)" BUILD_DATE="$(BUILD_DATE)" \
		./scripts/package-release.sh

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

