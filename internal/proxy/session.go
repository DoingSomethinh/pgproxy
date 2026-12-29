package proxy

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/DoingSomethinh/pgproxy/internal/protocol"
)

const maxEncryptionRequests = 3

const (
	clientSide = "client"
	serverSide = "server"
)

// readStartupMessage answers encryption requests with 'N' until the client
// sends a StartupMessage, and returns that packet.
func readStartupMessage(clientConn net.Conn) ([]byte, error) {
	for range maxEncryptionRequests {
		code, packet, err := protocol.ReadStartup(clientConn)
		if err != nil {
			return nil, fmt.Errorf("read startup: %w", err)
		}

		switch code {
		case protocol.SSLRequestCode, protocol.GSSEncRequestCode:
			if _, err := clientConn.Write([]byte{'N'}); err != nil {
				return nil, fmt.Errorf("reply to encryption request: %w", err)
			}
		case protocol.CancelRequestCode:
			return nil, errors.New("cancel requests are not supported")
		case protocol.Protocol3:
			return packet, nil
		default:
			return nil, fmt.Errorf("unknown startup code: %d", code)
		}
	}

	return nil, errors.New("too many encryption requests")
}

// isNormalClose reports whether err only means a connection was closed, by the peer or by us.
func isNormalClose(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed)
}

// handle runs one client session: start-up, dial Postgres, then relay messages both ways.
// On shutdown (ctx) an idle session is closed at once and a busy one after its Z.
// forceCtx closes the session no matter what.
func handle(ctx, forceCtx context.Context, clientConn net.Conn, serverAddr string, connID uint64) {
	start := time.Now()
	logger := slog.With("conn_id", connID)

	sessionDone := make(chan struct{})
	defer close(sessionDone)

	state := queryState{}

	// The watcher starts before the start-up, so a client that never sends
	// anything can still be closed. Closing clientConn alone ends the session.
	go func() {
		select {
		case <-sessionDone:
			return
		case <-ctx.Done():
		}

		if state.isIdle() {
			clientConn.Close()
			return
		}

		select {
		case <-sessionDone:
		case <-forceCtx.Done():
			logger.Warn("force closing connection")
			clientConn.Close()
		}
	}()

	defer func() {
		logger.Info("connection closed", "addr", clientConn.RemoteAddr(), "duration", time.Since(start))
	}()
	defer clientConn.Close()

	logger.Info("incoming connection", "addr", clientConn.RemoteAddr())

	startup, err := readStartupMessage(clientConn)
	if err != nil {
		if !isNormalClose(err) {
			logger.Error("startup failed", "error", err)
		}
		return
	}

	params := protocol.ParseStartupParams(startup)
	logger.Info("client details", "user", params["user"], "database", params["database"])

	serverConn, err := net.Dial("tcp", serverAddr)
	if err != nil {
		logger.Error("dial postgres", "error", err)
		return
	}
	defer serverConn.Close()

	if _, err := serverConn.Write(startup); err != nil {
		logger.Error("forward startup to postgres", "error", err)
		return
	}

	relayDone := make(chan struct{})

	// relay reads messages from src and writes them to dst until either side closes.
	// When it ends it closes both connections, so the other relay ends too.
	relay := func(dst, src net.Conn, side string) {
		defer func() { relayDone <- struct{}{} }()
		defer src.Close()
		defer dst.Close()

		reader := bufio.NewReader(src)
		writer := bufio.NewWriter(dst)
		rowCount := 0

		for {
			msgType, body, err := protocol.ReadMessage(reader)
			if err != nil {
				if errors.Is(err, io.EOF) && side == serverSide && !state.isIdle() {
					logger.Error("postgres connection dropped during a live query", "error", err)
				} else if !isNormalClose(err) {
					logger.Error("read message", "error", err)
				}
				return
			}

			switch {
			case side == clientSide && msgType == 'Q':
				state.begin(string(bytes.TrimSuffix(body, []byte{0})))
			case side == serverSide && msgType == 'E':
				state.fail()
			case side == serverSide && msgType == 'Z':
				finished := state.finish()
				if !finished.start.IsZero() {
					logger.Info("query done",
						"query", finished.query,
						"duration_ms", time.Since(finished.start).Milliseconds(),
						"failed", finished.failed)
				}
			}

			if msgType == 'D' {
				rowCount++
			} else {
				if rowCount > 0 {
					logger.Debug("rows", "from", side, "msg_type", "D", "count", rowCount)
					rowCount = 0
				}
				logger.Debug("message", "from", side, "msg_type", string(msgType))
			}

			if err := protocol.WriteMessage(writer, msgType, body); err != nil {
				logger.Error("write message", "error", err)
				return
			}

			// During shutdown a busy session ends right after its Z,
			// so the Z must be flushed to the client first.
			shuttingDown := side == serverSide && msgType == 'Z' && ctx.Err() != nil

			if reader.Buffered() == 0 || shuttingDown {
				if err := writer.Flush(); err != nil {
					logger.Error("flush", "error", err)
					return
				}
			}

			if shuttingDown {
				return
			}
		}
	}

	go relay(serverConn, clientConn, clientSide)
	go relay(clientConn, serverConn, serverSide)

	for range 2 {
		<-relayDone
	}
}
