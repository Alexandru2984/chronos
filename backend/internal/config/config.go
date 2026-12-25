package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime server, database, security, and simulation worker settings.
type Config struct {
	DatabaseURL        string
	HTTPAddr           string
	CSRFSecret         []byte
	CookieSecure       bool
	SessionTTL         time.Duration
	SimulationWorkers  int
	MaxJobTicks        int64
	TickDelay          time.Duration
	CORSAllowedOrigins []string
	StaticDir          string
	AllowTestMemStore  bool
}

// Load reads configuration from environment variables with production-safe defaults.
func Load() Config {
	httpAddr := strings.TrimSpace(os.Getenv("HTTP_ADDR"))
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	csrfRaw := strings.TrimSpace(os.Getenv("CSRF_SECRET"))
	var csrfSecret []byte
	if csrfRaw != "" {
		csrfSecret = []byte(csrfRaw)
	} else {
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		csrfSecret = []byte(hex.EncodeToString(buf))
	}

	cookieSecure, _ := strconv.ParseBool(os.Getenv("COOKIE_SECURE"))

	ttlHours := parseIntEnv("SESSION_TTL_HOURS", 168)
	if ttlHours < 1 {
		ttlHours = 24
	}

	workers := parseIntEnv("SIMULATION_WORKERS", 4)
	if workers < 1 {
		workers = 1
	}
	if workers > 32 {
		workers = 32
	}

	maxTicks := int64(parseIntEnv("MAX_JOB_TICKS", 1000))
	if maxTicks < 1 {
		maxTicks = 1000
	}

	tickDelayMs := parseIntEnv("SIMULATION_TICK_DELAY_MS", 0)
	if tickDelayMs < 0 {
		tickDelayMs = 0
	}

	var origins []string
	for _, o := range strings.Split(os.Getenv("CORS_ALLOWED_ORIGINS"), ",") {
		trimmed := strings.TrimSpace(o)
		if trimmed != "" {
			origins = append(origins, trimmed)
		}
	}

	allowMem, _ := strconv.ParseBool(os.Getenv("CHRONOS_E2E_MEMSTORE"))

	return Config{
		DatabaseURL:        strings.TrimSpace(os.Getenv("DATABASE_URL")),
		HTTPAddr:           httpAddr,
		CSRFSecret:         csrfSecret,
		CookieSecure:       cookieSecure,
		SessionTTL:         time.Duration(ttlHours) * time.Hour,
		SimulationWorkers:  workers,
		MaxJobTicks:        maxTicks,
		TickDelay:          time.Duration(tickDelayMs) * time.Millisecond,
		CORSAllowedOrigins: origins,
		StaticDir:          strings.TrimSpace(os.Getenv("STATIC_DIR")),
		AllowTestMemStore:  allowMem,
	}
}

func parseIntEnv(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}
