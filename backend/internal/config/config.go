package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Addr           string
	DatabaseURL    string
	SessionTTL     time.Duration
	CookieSecure   bool
	MaxJobTicks    int
	Workers        int
	CORSOrigins    []string
	MaxBodyBytes   int64
	MaxImportBytes int64
	ShutdownGrace  time.Duration
}

// Load reads configuration from the environment and applies safe defaults.
func Load() (Config, error) {
	cfg := Config{
		Addr:           envOr("CHRONOS_ADDR", ":8081"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		SessionTTL:     7 * 24 * time.Hour,
		CookieSecure:   envBool("CHRONOS_COOKIE_SECURE", false),
		MaxJobTicks:    envInt("CHRONOS_MAX_JOB_TICKS", 1000),
		Workers:        envInt("CHRONOS_WORKERS", 4),
		MaxBodyBytes:   2 << 20,  // 2 MiB
		MaxImportBytes: 10 << 20, // 10 MiB
		ShutdownGrace:  15 * time.Second,
	}
	if cfg.DatabaseURL == "" {
		cfg.DatabaseURL = "postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable"
	}
	if h := envInt("CHRONOS_SESSION_TTL_HOURS", 168); h > 0 {
		cfg.SessionTTL = time.Duration(h) * time.Hour
	}
	if origins := strings.TrimSpace(os.Getenv("CHRONOS_CORS_ORIGINS")); origins != "" {
		for _, o := range strings.Split(origins, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				cfg.CORSOrigins = append(cfg.CORSOrigins, o)
			}
		}
	}
	if cfg.MaxJobTicks < 1 || cfg.MaxJobTicks > 100000 {
		return Config{}, fmt.Errorf("CHRONOS_MAX_JOB_TICKS must be between 1 and 100000")
	}
	if cfg.Workers < 1 || cfg.Workers > 64 {
		return Config{}, fmt.Errorf("CHRONOS_WORKERS must be between 1 and 64")
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
