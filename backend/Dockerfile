# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder
WORKDIR /src

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/chronos ./cmd/chronos

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget \
    && addgroup -g 10001 -S chronos \
    && adduser -u 10001 -S -G chronos chronos

WORKDIR /app
COPY --from=builder /out/chronos /app/chronos

USER 10001:10001
EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=5 \
  CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/chronos"]
