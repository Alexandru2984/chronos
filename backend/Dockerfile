# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend ./backend
COPY migrations ./migrations
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/chronos ./backend/cmd/server

FROM alpine:3.21 AS runtime
RUN apk add --no-cache ca-certificates wget \
    && addgroup -S chronos -g 10001 \
    && adduser -S chronos -u 10001 -G chronos -h /app
USER chronos
WORKDIR /app
COPY --from=build /out/chronos /app/chronos
COPY --chown=chronos:chronos migrations /app/migrations
COPY --chown=chronos:chronos api /app/api
ENV MIGRATIONS_DIR=/app/migrations \
    PORT=8080 \
    SIM_WORKERS=4
EXPOSE 8080
ENTRYPOINT ["/app/chronos"]
