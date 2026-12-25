package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Port            string
	DatabaseURL     string
	MigrationsPath  string
	SessionTTLHours int
	CookieSecure    bool
	CookieName      string
	MaxSimTicks     int
	WorkerCount     int
}

func Load() (Config, error) {
	cfg := Config{
		Port:            getenv("PORT", "8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		MigrationsPath:  getenv("MIGRATIONS_PATH", "file://migrations"),
		SessionTTLHours: getenvInt("SESSION_TTL_HOURS", 24*7),
		CookieSecure:    getenvBool("COOKIE_SECURE", false),
		CookieName:      getenv("COOKIE_NAME", "chronos_session"),
		MaxSimTicks:     getenvInt("MAX_SIM_TICKS", 1000),
		WorkerCount:     getenvInt("WORKER_COUNT", 2),
	}
	if cfg.DatabaseURL == "" {
		return cfg, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.MaxSimTicks <= 0 || cfg.MaxSimTicks > 100000 {
		return cfg, fmt.Errorf("MAX_SIM_TICKS must be between 1 and 100000")
	}
	if cfg.WorkerCount <= 0 || cfg.WorkerCount > 16 {
		return cfg, fmt.Errorf("WORKER_COUNT must be between 1 and 16")
	}
	return cfg, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func getenvBool(key string, def bool) bool {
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
