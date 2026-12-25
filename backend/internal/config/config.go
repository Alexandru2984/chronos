package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port               string
	DatabaseURL        string
	AllowedOrigins     []string
	SessionTTL         time.Duration
	CookieSecure       bool
	MaxJobTicks        int64
	WorkerCount        int
	MaxRequestBodySize int64
	LogLevel           string
	Environment        string
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:               getEnv("PORT", "8080"),
		DatabaseURL:        getEnv("DATABASE_URL", ""),
		AllowedOrigins:     parseList(getEnv("ALLOWED_ORIGINS", "http://127.0.0.1:8080,http://localhost:8080,http://127.0.0.1:5173,http://localhost:5173")),
		SessionTTL:         time.Duration(getEnvInt("SESSION_TTL_HOURS", 168)) * time.Hour,
		CookieSecure:       getEnvBool("COOKIE_SECURE", false),
		MaxJobTicks:        getEnvInt64("MAX_JOB_TICKS", 1000),
		WorkerCount:        getEnvInt("SIMULATION_WORKERS", 4),
		MaxRequestBodySize: getEnvInt64("MAX_REQUEST_BODY_BYTES", 5*1024*1024),
		LogLevel:           getEnv("LOG_LEVEL", "info"),
		Environment:        getEnv("APP_ENV", "production"),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.MaxJobTicks < 1 || cfg.MaxJobTicks > 100000 {
		return nil, fmt.Errorf("MAX_JOB_TICKS must be between 1 and 100000")
	}
	if cfg.WorkerCount < 1 || cfg.WorkerCount > 64 {
		return nil, fmt.Errorf("SIMULATION_WORKERS must be between 1 and 64")
	}
	if cfg.MaxRequestBodySize < 1024 {
		return nil, fmt.Errorf("MAX_REQUEST_BODY_BYTES must be at least 1024")
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := getEnv(key, "")
	if v == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvInt64(key string, fallback int64) int64 {
	v := getEnv(key, "")
	if v == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.ToLower(getEnv(key, ""))
	if v == "" {
		return fallback
	}
	return v == "true" || v == "1" || v == "yes"
}

func parseList(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
