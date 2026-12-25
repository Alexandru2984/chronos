// Package config reads and validates environment configuration.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"chronos/internal/service"
)

// Cookie security modes.
const (
	CookieAuto   = "auto"
	CookieAlways = "true"
	CookieNever  = "false"
)

// Config is the runtime configuration.
type Config struct {
	DatabaseURL       string
	DatabasePassword  string // from CHRONOS_DATABASE_PASSWORD_FILE; overrides the URL
	ListenAddr        string
	Workers           int
	SessionTTL        time.Duration
	CookieSecure      string
	AllowedOrigins    []string
	AuthRatePerMinute int
	Limits            service.Limits
}

// Load reads CHRONOS_* variables and fails on the first invalid value.
func Load(getenv func(string) string) (Config, error) {
	defaults := service.DefaultLimits()
	c := Config{
		DatabaseURL:  getenv("CHRONOS_DATABASE_URL"),
		ListenAddr:   value(getenv, "CHRONOS_LISTEN_ADDR", ":8080"),
		CookieSecure: value(getenv, "CHRONOS_COOKIE_SECURE", CookieAuto),
		Limits:       defaults,
	}
	if c.DatabaseURL == "" {
		// Libpq variables avoid URL-encoding a password into a connection string.
		if getenv("PGHOST") == "" {
			return c, errors.New("set CHRONOS_DATABASE_URL or the PG* variables")
		}
	}
	if path := getenv("CHRONOS_DATABASE_PASSWORD_FILE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return c, fmt.Errorf("CHRONOS_DATABASE_PASSWORD_FILE: %w", err)
		}
		if c.DatabasePassword = strings.TrimRight(string(data), "\r\n"); c.DatabasePassword == "" {
			return c, errors.New("CHRONOS_DATABASE_PASSWORD_FILE is empty")
		}
	}
	switch c.CookieSecure {
	case CookieAuto, CookieAlways, CookieNever:
	default:
		return c, errors.New("CHRONOS_COOKIE_SECURE must be auto, true or false")
	}
	for _, origin := range strings.Split(getenv("CHRONOS_ALLOWED_ORIGINS"), ",") {
		if origin = strings.TrimSuffix(strings.TrimSpace(origin), "/"); origin == "" {
			continue
		}
		if !strings.HasPrefix(origin, "http://") && !strings.HasPrefix(origin, "https://") {
			return c, errors.New("CHRONOS_ALLOWED_ORIGINS entries must be http(s) origins")
		}
		c.AllowedOrigins = append(c.AllowedOrigins, origin)
	}

	var err error
	number := func(name string, fallback, low, high int64) int64 {
		raw := getenv(name)
		if raw == "" || err != nil {
			return fallback
		}
		n, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || n < low || n > high {
			err = fmt.Errorf("%s must be an integer between %d and %d", name, low, high)
			return fallback
		}
		return n
	}
	c.Workers = int(number("CHRONOS_WORKERS", 2, 1, 32))
	c.AuthRatePerMinute = int(number("CHRONOS_AUTH_RATE_PER_MINUTE", 60, 1, 100_000))
	c.Limits.MaxJobTicks = number("CHRONOS_MAX_JOB_TICKS", defaults.MaxJobTicks, 1, 100_000)
	c.Limits.MaxTimelineTick = number("CHRONOS_MAX_TIMELINE_TICK", defaults.MaxTimelineTick, 1, 1_000_000)
	c.SessionTTL = time.Duration(number("CHRONOS_SESSION_TTL_HOURS", 168, 1, 24*365)) * time.Hour
	return c, err
}

func value(getenv func(string) string, name, fallback string) string {
	if v := getenv(name); v != "" {
		return v
	}
	return fallback
}

// Getenv is the production environment source.
var Getenv = os.Getenv
