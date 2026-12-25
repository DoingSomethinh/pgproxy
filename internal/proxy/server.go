package proxy

import (
	"fmt"
	"log/slog"
	"net"
	"sync/atomic"
)

func ListenAndServe(listenAddr, serverAddr string) error {
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", listenAddr, err)
	}

	var nextID atomic.Uint64
	for {
		clientConn, err := listener.Accept()
		if err != nil {
			slog.Error("error accepting connection", "error", err)
			continue
		}

		go handle(clientConn, serverAddr, nextID.Add(1))
	}
}
