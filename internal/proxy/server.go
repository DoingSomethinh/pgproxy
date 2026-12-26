package proxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const shutdownTimeout = 30 * time.Second

// ListenAndServe accepts clients on listenAddr and relays each one to Postgres at serverAddr.
// When ctx is cancelled it stops accepting, waits for sessions to finish,
// and force-closes whatever is left after shutdownTimeout. A clean shutdown returns nil.
func ListenAndServe(ctx context.Context, listenAddr, serverAddr string) error {
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", listenAddr, err)
	}

	forceCtx, forceClose := context.WithCancel(context.Background())
	defer forceClose()

	go func() {
		<-ctx.Done()
		listener.Close()
	}()

	var nextID atomic.Uint64
	var wg sync.WaitGroup

	for {
		clientConn, err := listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				break
			}
			slog.Error("accept connection", "error", err)
			continue
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			handle(ctx, forceCtx, clientConn, serverAddr, nextID.Add(1))
		}()
	}

	allDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(allDone)
	}()

	select {
	case <-allDone:
	case <-time.After(shutdownTimeout):
		slog.Warn("shutdown deadline reached")
		forceClose()
		<-allDone
	}

	return nil
}
