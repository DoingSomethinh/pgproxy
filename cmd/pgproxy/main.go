package main

import (
	"context"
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

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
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
