// Package config loads runtime configuration from environment variables with
// safe defaults.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the backend runtime configuration.
type Config struct {
	DatabaseURL     string
	MigrationsDir   string
	Port            string
	Workers         int
	SessionTTL      time.Duration
	CookieSecure    bool
	CORSOrigins     []string
	MaxRequestBytes int64
}

// Load reads configuration from the environment.
func Load() Config {
	return Config{
		DatabaseURL:     env("DATABASE_URL", "postgres://chronos:chronos@127.0.0.1:5432/chronos?sslmode=disable"),
		MigrationsDir:   env("MIGRATIONS_DIR", ""),
		Port:            env("PORT", "8080"),
		Workers:         envInt("SIM_WORKERS", 4),
		SessionTTL:      time.Duration(envInt("SESSION_TTL_HOURS", 168)) * time.Hour,
		CookieSecure:    envBool("COOKIE_SECURE", false),
		CORSOrigins:     envList("CORS_ORIGINS"),
		MaxRequestBytes: int64(envInt("MAX_REQUEST_BYTES_MB", 8) * 1024 * 1024),
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def
	}
	return n
}

func envBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func envList(key string) []string {
	v := os.Getenv(key)
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
