package config

import (
	"log/slog"
	"testing"
)

func TestLoadDefaultsAndOverrides(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("default Load() failed: %v", err)
	}
	if cfg.Port != "8484" || cfg.MaxConcurrentJobs != 3 || cfg.MaxBodyMB != 50 || cfg.LogLevel != slog.LevelInfo || cfg.TemplatesDir != "./templates" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	t.Setenv("PORT", "9090")
	t.Setenv("API_KEY", "secret-key")
	t.Setenv("MAX_CONCURRENT_JOBS", "5")
	t.Setenv("MAX_BODY_MB", "128")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("TMP_DIR", "/tmp/pdfgen")
	t.Setenv("TEMPLATES_DIR", "/app/templates")

	cfg, err = Load()
	if err != nil {
		t.Fatalf("override Load() failed: %v", err)
	}
	if cfg.Port != "9090" || cfg.APIKey != "secret-key" || cfg.MaxConcurrentJobs != 5 || cfg.MaxBodyMB != 128 || cfg.LogLevel != slog.LevelDebug || cfg.TmpDir != "/tmp/pdfgen" || cfg.TemplatesDir != "/app/templates" {
		t.Fatalf("unexpected overrides: %+v", cfg)
	}

	t.Setenv("MAX_CONCURRENT_JOBS", "0")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for non-positive MAX_CONCURRENT_JOBS")
	}
}
