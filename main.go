package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("service stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	timeout, err := time.ParseDuration(env("OLLAMA_TIMEOUT", "90s"))
	if err != nil || timeout <= 0 {
		return errors.New("OLLAMA_TIMEOUT must be a positive duration such as 90s")
	}
	modelName := env("OLLAMA_MODEL", "qwen2.5:0.5b")
	ollamaURL := env("OLLAMA_URL", "http://127.0.0.1:11434")
	ollama, err := newOllama(ollamaURL, modelName, timeout)
	if err != nil {
		return err
	}
	databasePath := env("DB_PATH", "data/chat.db")
	database, err := openStore(ctx, databasePath)
	if err != nil {
		return err
	}
	defer database.db.Close()

	addr := env("HTTP_ADDR", "127.0.0.1:8080")
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           newAPI(database, ollama, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- server.Serve(listener)
	}()
	logger.Info("service started", "addr", listener.Addr(), "model", modelName)

	select {
	case err := <-serverDone:
		return err
	case <-ctx.Done():
	}

	// Give requests time to finish before closing the database.
	shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		_ = server.Close()
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	logger.Info("service stopped")
	return nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
