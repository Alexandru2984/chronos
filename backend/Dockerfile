# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/chronos ./cmd/chronos

FROM alpine:3.22 AS runtime
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S -g 10001 chronos \
    && adduser -S -u 10001 -G chronos chronos
COPY --from=builder /out/chronos /usr/local/bin/chronos
USER 10001:10001
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/chronos"]
