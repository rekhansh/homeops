# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM ghcr.io/cirruslabs/flutter:3.24.5 AS ui-builder
WORKDIR /src/ui
COPY ui/pubspec.yaml ui/analysis_options.yaml ./
COPY ui/lib ./lib
COPY ui/assets ./assets
COPY ui/web ./web
RUN flutter create --platforms=web . && \
    flutter pub get && \
    flutter build web --release

FROM --platform=$BUILDPLATFORM golang:1.23-alpine AS builder
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
ARG VERSION=0.1.0-dev

WORKDIR /src/backend
COPY backend/go.mod ./
COPY backend/ ./
RUN rm -rf internal/webui/dist/*
COPY --from=ui-builder /src/ui/build/web/ ./internal/webui/dist/

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} GOARM=${TARGETVARIANT#v} \
    go build -ldflags="-s -w -X github.com/homeops-dev/homeops/internal/buildinfo.Version=${VERSION}" \
    -o /out/homeopsd ./cmd/homeopsd && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} GOARM=${TARGETVARIANT#v} \
    go build -ldflags="-s -w -X github.com/homeops-dev/homeops/internal/buildinfo.Version=${VERSION}" \
    -o /out/homeops ./cmd/homeops

FROM alpine:3.21
RUN apk add --no-cache ca-certificates docker-cli docker-cli-compose tzdata

COPY --from=builder /out/homeopsd /usr/local/bin/homeopsd
COPY --from=builder /out/homeops /usr/local/bin/homeops

ENV HOMEOPS_IN_CONTAINER=true \
    HOMEOPS_DATA_DIR=/data \
    HOMEOPS_ADDR=0.0.0.0:8080

VOLUME ["/data"]
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/homeopsd"]
