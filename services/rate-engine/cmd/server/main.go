// Command server runs the LandedTT rate engine HTTP API.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/api"
	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/calculator"
	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/store"
	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/tariff"
)

var version = "dev"

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe the local /healthz endpoint and exit (used by container HEALTHCHECK)")
	flag.Parse()
	if *healthcheck {
		os.Exit(probe())
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	dataset, err := tariff.Load()
	if err != nil {
		logger.Error("load dataset", "error", err)
		os.Exit(1)
	}
	if path := env("LANDEDTT_DATASET", ""); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			logger.Error("read dataset override", "path", path, "error", err)
			os.Exit(1)
		}
		if dataset, err = tariff.Parse(raw); err != nil {
			logger.Error("parse dataset override", "path", path, "error", err)
			os.Exit(1)
		}
	}

	addr := env("RATE_ENGINE_ADDR", "")
	if addr == "" {
		addr = ":" + env("PORT", "8081")
	}
	origins := strings.Split(env("CORS_ALLOWED_ORIGINS", "*"), ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}

	cfg := api.Config{AllowedOrigins: origins, Version: env("APP_VERSION", version), Logger: logger}

	// Quote history is optional: when DATABASE_URL is unset the API runs stateless.
	if dsn := env("DATABASE_URL", ""); dsn != "" {
		pg, err := store.Open(context.Background(), dsn)
		if err != nil {
			logger.Error("connect database", "error", err)
			os.Exit(1)
		}
		defer pg.Close()
		cfg.QuoteStore = pg
		logger.Info("quote history enabled")
	}
	srv := api.NewServer(calculator.New(dataset), cfg)

	readTimeout := duration("HTTP_READ_TIMEOUT", 10*time.Second)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       readTimeout,
		WriteTimeout:      duration("HTTP_WRITE_TIMEOUT", 15*time.Second),
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("rate engine listening", "addr", addr, "version", cfg.Version, "couriers", len(dataset.Couriers), "dataset_verified", dataset.LastVerifiedDate)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	stop()
	srv.SetReady(false)
	logger.Info("shutdown signal received")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), duration("SHUTDOWN_TIMEOUT", 15*time.Second))
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped")
}

func duration(key string, def time.Duration) time.Duration {
	v := env(key, "")
	if v == "" {
		return def
	}
	if secs, err := strconv.Atoi(v); err == nil {
		return time.Duration(secs) * time.Second
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d
	}
	return def
}

// probe performs an HTTP GET against the local health endpoint.
func probe() int {
	port := env("PORT", "8081")
	if addr := env("RATE_ENGINE_ADDR", ""); addr != "" {
		if _, p, err := net.SplitHostPort(addr); err == nil && p != "" {
			port = p
		}
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%s/healthz", port))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
