FROM golang:1.26-alpine AS build
WORKDIR /app
RUN apk add --no-cache ca-certificates git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/chronos ./cmd/server

FROM alpine:3.20
RUN adduser -D -H -u 10001 appuser && apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=build /out/chronos /app/chronos
USER appuser
EXPOSE 8080
CMD ["/app/chronos"]
