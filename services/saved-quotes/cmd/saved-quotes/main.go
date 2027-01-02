package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/natalia-79/caribbean-skybox-calc/services/saved-quotes/internal/quotes"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func run(args []string) error {
	command := "serve"
	if len(args) > 1 {
		return errors.New("usage: saved-quotes [serve|migrate|healthcheck|version]")
	}
	if len(args) == 1 {
		command = args[0]
	}
	port := env("PORT", "8087")
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return errors.New("PORT must be between 1 and 65535")
	}
	switch command {
	case "version":
		fmt.Println(version)
		return nil
	case "healthcheck", "-healthcheck", "--healthcheck":
		client := http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://127.0.0.1:" + port + "/readyz")
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("readiness returned HTTP %d", resp.StatusCode)
		}
		return nil
	case "serve", "migrate":
	default:
		return fmt.Errorf("unknown command %q", command)
	}
	autoMigrate, err := strconv.ParseBool(env("AUTO_MIGRATE", "true"))
	if err != nil {
		return errors.New("AUTO_MIGRATE must be true or false")
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return errors.New("invalid DATABASE_URL")
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	store := &quotes.Store{DB: db}

	startCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for {
		pingCtx, pingCancel := context.WithTimeout(startCtx, 3*time.Second)
		err = db.PingContext(pingCtx)
		pingCancel()
		if err == nil {
			break
		}
		select {
		case <-startCtx.Done():
			return errors.New("could not connect to PostgreSQL before the startup timeout")
		case <-time.After(time.Second):
			slog.Info("waiting for PostgreSQL")
		}
	}
	if command == "migrate" || autoMigrate {
		count, err := store.Migrate(startCtx)
		if err != nil {
			return fmt.Errorf("migrate database: %w", err)
		}
		slog.Info("database migrations complete", "applied", count)
	} else if err := store.Ready(startCtx); err != nil {
		return fmt.Errorf("database is not ready: %w", err)
	}
	if command == "migrate" {
		return nil
	}
	cancel()

	server := &http.Server{
		Addr:              net.JoinHostPort("", port),
		Handler:           quotes.NewAPI(store),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 * 1024,
	}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	slog.Info("saved-quotes listening", "port", port, "version", version)
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
