# syntax=docker/dockerfile:1.7

ARG VERSION=0.9.14

FROM node:26.15.1-bookworm-slim AS frontend-build

ENV NPM_CONFIG_PREFIX=/home/node/.local \
    PATH=/home/node/.local/bin:$PATH

WORKDIR /src/frontend
RUN chown node:node /src/frontend
USER node
RUN --mount=type=secret,id=npmrc,target=/home/node/.npmrc,uid=1000,gid=1000,required=false \
    npm install --global pnpm@11.25.0
COPY --chown=node:node frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN --mount=type=secret,id=npmrc,target=/home/node/.npmrc,uid=1000,gid=1000,required=false \
    pnpm install --frozen-lockfile
COPY --chown=node:node frontend/ ./
RUN pnpm build

FROM golang:1.27.5-bookworm AS go-build

ARG VERSION
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

ENV GOPATH=/home/build/go \
    GOMODCACHE=/home/build/go/pkg/mod \
    GOCACHE=/home/build/.cache/go-build

RUN useradd --create-home --home-dir /home/build --shell /usr/sbin/nologin build \
    && install -d -m 0755 -o build -g build /src /out

WORKDIR /src
USER build

COPY --chown=build:build go.mod go.sum ./
RUN go mod download
COPY --chown=build:build . .
COPY --chown=build:build --from=frontend-build /src/frontend/dist ./frontend/dist
RUN CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w \
      -X github.com/xigemax/apace/internal/version.Version=${VERSION} \
      -X github.com/xigemax/apace/internal/version.Commit=${COMMIT} \
      -X github.com/xigemax/apace/internal/version.Date=${BUILD_DATE}" \
    -o /out/apace-web \
    ./cmd/apace-web

FROM debian:bookworm-slim AS runtime

ARG VERSION
ARG COMMIT=unknown

RUN apt-get update \
    && apt-get install --yes --no-install-recommends ca-certificates curl tzdata \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 apace \
    && useradd --uid 10001 --gid 10001 --home-dir /home/apace --shell /usr/sbin/nologin --no-create-home apace \
    && install -d -m 0700 -o 10001 -g 10001 /data /home/apace

LABEL org.opencontainers.image.title="Apace" \
      org.opencontainers.image.description="Local-first temporary tunnel control plane" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.source="https://github.com/xigemax/apace"

COPY --chmod=0755 --from=go-build /out/apace-web /usr/local/bin/apace-web

ENV APACE_DATA_DIR=/data \
    APACE_WEB_LISTEN=0.0.0.0:8080 \
    HOME=/home/apace \
    USER=apace

WORKDIR /home/apace
USER 10001:10001

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=5 \
    CMD curl --fail --silent --show-error http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/apace-web"]
