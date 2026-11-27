# syntax=docker/dockerfile:1.7

ARG NODE_VERSION=24.11.1
ARG GO_VERSION=1.26.0
ARG VERSION=0.8.91

FROM node:${NODE_VERSION}-bookworm-slim AS frontend-build

WORKDIR /src/frontend
RUN --mount=type=secret,id=npmrc,target=/root/.npmrc,required=false \
    npm install --global pnpm@11.25.0
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN --mount=type=secret,id=npmrc,target=/root/.npmrc,required=false \
    pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm build

FROM golang:${GO_VERSION}-bookworm AS go-build

ARG VERSION
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend-build /src/frontend/dist ./frontend/dist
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
    && rm -rf /var/lib/apt/lists/*

LABEL org.opencontainers.image.title="Apace" \
      org.opencontainers.image.description="Local-first temporary tunnel control plane" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.source="https://github.com/xigemax/apace"

COPY --from=go-build /out/apace-web /usr/local/bin/apace-web

RUN mkdir -p /data /home/apace \
    && chown -R 10001:10001 /data /home/apace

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
