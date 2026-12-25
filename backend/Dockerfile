# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS builder
WORKDIR /app
RUN apk add --no-cache ca-certificates git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd/server

FROM alpine:3.20
RUN addgroup -S chronos && adduser -S chronos -G chronos
WORKDIR /app
RUN apk add --no-cache ca-certificates wget
COPY --from=builder /app/server /app/server
COPY --from=builder /app/migrations /app/migrations
USER chronos
EXPOSE 8080
ENV PORT=8080
CMD ["/app/server"]
