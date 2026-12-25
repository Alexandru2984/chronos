package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port               string
	DatabaseURL        string
	MaxJobTicks        int64
	WorkerCount        int
	SessionTTL         time.Duration
	CookieSecure       bool
	CORSAllowedOrigins []string
	RequestMaxBytes    int64
}

func Load() Config {
	return Config{
		Port:               getEnv("PORT", "8080"),
		DatabaseURL:        getEnv("DATABASE_URL", "postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable"),
		MaxJobTicks:        getEnvInt64("MAX_JOB_TICKS", 1000),
		WorkerCount:        int(getEnvInt64("WORKER_COUNT", 4)),
		SessionTTL:         time.Duration(getEnvInt64("SESSION_TTL_HOURS", 168)) * time.Hour,
		CookieSecure:       getEnvBool("COOKIE_SECURE", false),
		CORSAllowedOrigins: splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:8080,http://127.0.0.1:8080,http://localhost:5173")),
		RequestMaxBytes:    getEnvInt64("REQUEST_MAX_BYTES", 10*1024*1024), // 10 MiB for universe imports
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt64(key string, fallback int64) int64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
