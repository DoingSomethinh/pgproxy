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

func logGoRoutineCount() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		slog.Info("number of go-routines", "count", runtime.NumGoroutine())
	}
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	slog.Info("pgproxy starting")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go logGoRoutineCount()

	err := proxy.ListenAndServe(ctx, ":6432", "localhost:5432")
	if err != nil {
		slog.Error("error listening on the address", "error", err)
		os.Exit(1)
	}

	slog.Info("proxy stopped")
}
