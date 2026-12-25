# syntax=docker/dockerfile:1.7

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/chronos ./cmd/server

FROM alpine:3.22
RUN apk add --no-cache ca-certificates wget \
    && addgroup -S chronos -g 10001 \
    && adduser -S -D -H -u 10001 -G chronos chronos
COPY --from=build /out/chronos /usr/local/bin/chronos
USER 10001:10001
EXPOSE 8081
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s --retries=10 \
    CMD wget -qO- http://127.0.0.1:8081/readyz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/chronos"]
