package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

// Config holds microservice runtime configuration loaded from environment variables.
type Config struct {
	Port              string
	APIKey            string
	MaxConcurrentJobs int
	MaxBodyMB         int
	LogLevel          slog.Level
	TmpDir            string
	TemplatesDir      string
}

// Load reads configuration from environment variables with safe defaults.
func Load() (Config, error) {
	cfg := Config{
		Port:              envOrDefault("PORT", "8484"),
		APIKey:            os.Getenv("API_KEY"),
		MaxConcurrentJobs: 3,
		MaxBodyMB:         50,
		LogLevel:          slog.LevelInfo,
		TmpDir:            strings.TrimSpace(os.Getenv("TMP_DIR")),
		TemplatesDir:      envOrDefault("TEMPLATES_DIR", "./templates"),
	}

	var err error
	if cfg.MaxConcurrentJobs, err = parsePositiveInt("MAX_CONCURRENT_JOBS", cfg.MaxConcurrentJobs); err != nil {
		return Config{}, err
	}
	if cfg.MaxBodyMB, err = parsePositiveInt("MAX_BODY_MB", cfg.MaxBodyMB); err != nil {
		return Config{}, err
	}
	if raw := strings.TrimSpace(os.Getenv("LOG_LEVEL")); raw != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(strings.ToUpper(raw))); err != nil {
			return Config{}, fmt.Errorf("invalid LOG_LEVEL %q: %w", raw, err)
		}
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parsePositiveInt(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", key, raw)
	}
	return v, nil
}
