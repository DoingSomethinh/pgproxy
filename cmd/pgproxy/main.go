package main

import (
	"log/slog"
	"os"
	"runtime"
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

	go logGoRoutineCount()

	err := proxy.ListenAndServe(":6432", "localhost:5432")
	if err != nil {
		slog.Error("error listening on the address", "error", err)
		os.Exit(1)
	}
}
