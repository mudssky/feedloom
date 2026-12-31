# syntax=docker/dockerfile:1

ARG NODE_IMAGE=node:24-slim
ARG GO_IMAGE=golang:1.27-bookworm
ARG RUNTIME_IMAGE=alpine:3.20
ARG NPM_REGISTRY=
ARG GOPROXY=

FROM ${NODE_IMAGE} AS web-builder
ARG NPM_REGISTRY
WORKDIR /src/web
ENV COREPACK_NPM_REGISTRY=${NPM_REGISTRY}
ENV pnpm_config_registry=${NPM_REGISTRY}
RUN corepack enable && corepack prepare pnpm@latest --activate
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm run build && touch dist/.gitkeep

FROM ${GO_IMAGE} AS go-builder
ARG GOPROXY
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown
ENV GOPROXY=${GOPROXY}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.date=${BUILD_DATE}" \
    -o /out/feedloom ./cmd/feedloom

FROM ${RUNTIME_IMAGE} AS runtime
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 1000 -g feedloom feedloom \
 && mkdir -p /app /data \
 && chown -R 1000:1000 /app /data

COPY --from=go-builder --chmod=0755 /out/feedloom /app/feedloom

ENV FEEDLOOM_LISTEN_ADDR=0.0.0.0:8080

EXPOSE 8080
USER 1000:1000
WORKDIR /data

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD ["/app/feedloom", "healthcheck", "--url", "http://127.0.0.1:8080"]

ENTRYPOINT ["/app/feedloom"]
CMD ["serve"]
