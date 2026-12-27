package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/DoingSomethinh/pgproxy/internal/proxy"
)

// logGoroutineCount logs the number of goroutines every 5 seconds, to spot leaks.
func logGoroutineCount() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		slog.Info("goroutines", "count", runtime.NumGoroutine())
	}
}

func getLogLevel() (slog.Level, error) {
	logLevel := os.Getenv("LOG_LEVEL")

	switch logLevel {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil

	default:
		var err error
		if logLevel != "" {
			err = fmt.Errorf("typo in log-level: %v", logLevel)
		}
		return slog.LevelInfo, err
	}
}

func main() {
	logLevel, err := getLogLevel()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel})))
	if err != nil {
		slog.Warn("warning while extracting log-level", "warning", err)
	}

	slog.Info("pgproxy starting")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go logGoroutineCount()

	if err := proxy.ListenAndServe(ctx, ":6432", "localhost:5432"); err != nil {
		slog.Error("proxy failed", "error", err)
		os.Exit(1)
	}

	slog.Info("proxy stopped")
}
