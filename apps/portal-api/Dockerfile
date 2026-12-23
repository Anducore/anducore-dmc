# syntax=docker/dockerfile:1.7

ARG GO_IMAGE=golang:1.27-alpine
ARG RUNTIME_IMAGE=alpine:3.21

FROM ${GO_IMAGE} AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY packages/licensing ./packages/licensing
COPY packages/updatemeta ./packages/updatemeta
COPY contracts/legal ./contracts/legal
COPY apps/portal-api ./apps/portal-api

ARG VERSION=0.1.0-dev
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/portal-api \
    ./apps/portal-api/cmd/portal-api

FROM ${RUNTIME_IMAGE}

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 10001 -S portal \
    && adduser -u 10001 -S -G portal -H -h /nonexistent -s /sbin/nologin portal

COPY --from=build /out/portal-api /usr/local/bin/portal-api

USER portal:portal
EXPOSE 8090

ENTRYPOINT ["/usr/local/bin/portal-api"]
