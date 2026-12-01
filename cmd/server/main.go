package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Kai1313/go-pdf-generator/internal/config"
	"github.com/Kai1313/go-pdf-generator/internal/handler"
	"github.com/Kai1313/go-pdf-generator/internal/middleware"
	"github.com/Kai1313/go-pdf-generator/internal/renderer"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("config_load_failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	reg, err := renderer.NewDefaultRegistry(cfg.TemplatesDir)
	if err != nil {
		logger.Error("templates_load_failed", slog.String("dir", cfg.TemplatesDir), slog.String("error", err.Error()))
		os.Exit(1)
	}

	sem := middleware.NewSemaphore(cfg.MaxConcurrentJobs)
	auth := middleware.APIKeyAuth(cfg.APIKey)

	reportHandler := auth(
		sem.Limit(
			middleware.DecompressAndLimit(cfg.MaxBodyMB)(
				handler.Reports(cfg.TmpDir, reg.Open),
			),
		),
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handler.Health(sem.Active, cfg.MaxConcurrentJobs))
	mux.Handle("GET /api/v1/templates", auth(handler.Templates(reg)))
	mux.Handle("POST /api/v1/reports", reportHandler)
	mux.Handle("POST /api/v1/reports/{template}", reportHandler)

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      middleware.RequestLogger(logger)(middleware.Recover(logger)(mux)),
		ReadTimeout:  120 * time.Second,
		WriteTimeout: 300 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("server_starting",
			slog.String("port", cfg.Port),
			slog.Int("max_concurrent_jobs", cfg.MaxConcurrentJobs),
			slog.Int("max_body_mb", cfg.MaxBodyMB),
			slog.Int("templates_loaded", len(reg.List())),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server_failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("server_shutdown_failed", slog.String("error", err.Error()))
	}
}
