# Chronos backend — multi-stage build
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/chronos .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget \
    && addgroup -S chronos && adduser -S chronos -G chronos
WORKDIR /app
COPY --from=build /out/chronos /app/chronos
USER chronos
EXPOSE 8080
ENV PORT=8080 GIN_MODE=release
ENTRYPOINT ["/app/chronos"]
