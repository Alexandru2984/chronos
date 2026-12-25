package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port        string
	DatabaseURL string
	SessionTTL  int
	MaxJobTicks int
	Workers     int
	CORSOrigin  string
}

func Load() Config {
	c := Config{
		Port:        env("PORT", "8080"),
		DatabaseURL: env("DATABASE_URL", "postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable"),
		SessionTTL:  24 * 3600,
		MaxJobTicks: 1000,
		Workers:     4,
		CORSOrigin:  env("CORS_ORIGIN", "*"),
	}
	if v := os.Getenv("SESSION_TTL"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.SessionTTL = n
		}
	}
	if v := os.Getenv("MAX_JOB_TICKS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.MaxJobTicks = n
		}
	}
	if v := os.Getenv("WORKERS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Workers = n
		}
	}
	return c
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
