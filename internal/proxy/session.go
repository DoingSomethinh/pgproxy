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

func handle(ctx, forceCtx context.Context, clientConn net.Conn, serverAddr string, connectionID uint64) {
	start := time.Now()
	logger := slog.With("conn_id", connectionID)

	sessionDone := make(chan struct{})
	defer close(sessionDone)

	state := queryState{}

	watcher := func() {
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
	}
	go watcher()

	defer func() {
		logger.Info("connection closed", "addr", clientConn.RemoteAddr(), "total_time", time.Since(start))
	}()
	defer clientConn.Close()

	logger.Info("incoming connection", "addr", clientConn.RemoteAddr())

	startupMessage, err := readStartupMessage(clientConn)
	if err != nil {
		if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
			logger.Error("startup failed", "error", err)
		}
		return
	}

	params := protocol.ParseStartupParams(startupMessage)
	logger.Info("connection details", "user", params["user"], "database", params["database"])

	serverConn, err := net.Dial("tcp", serverAddr)
	if err != nil {
		logger.Error("dial postgres", "error", err)
		return
	}
	defer serverConn.Close()

	if _, err := serverConn.Write(startupMessage); err != nil {
		logger.Error("forward startup to postgres", "error", err)
		return
	}

	done := make(chan struct{})
	writeToDone := func() {
		done <- struct{}{}
	}

	relay := func(dest, src net.Conn, label string) {
		defer writeToDone()

		defer src.Close()
		defer dest.Close()

		dataRowCount := 0
		bufferedSrc := bufio.NewReader(src)
		bufferedDest := bufio.NewWriter(dest)

		for {
			msgType, body, err := protocol.ReadMessage(bufferedSrc)
			if err != nil {
				if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
					logger.Error("read message", "error", err)
				}
				return
			}

			if label == "client" && msgType == 'Q' {
				state.begin(string(bytes.TrimSuffix(body, []byte{0})))
			} else if label == "server" && msgType == 'E' {
				state.fail()
			} else if label == "server" && msgType == 'Z' {
				stateData := state.finish()
				if !stateData.start.IsZero() {
					logger.Info("query done", "query", stateData.query, "duration_ms", time.Since(stateData.start).Milliseconds(), "failed", stateData.failed)
				}
			}

			if msgType == 'D' {
				dataRowCount++
			} else {
				if dataRowCount > 0 {
					logger.Info("message details", "origin", label, "msg_type", string('D'), "total_count", dataRowCount)
					dataRowCount = 0
				}
				logger.Info("message details", "origin", label, "msg_type", string(msgType))

			}

			err = protocol.WriteMessage(bufferedDest, msgType, body)
			if err != nil {
				logger.Error("write message", "error", err)
				return
			}
			if bufferedSrc.Buffered() == 0 {
				err = bufferedDest.Flush()
				if err != nil {
					logger.Error("flush", "error", err)
					return
				}
			}

			if label == "server" && msgType == 'Z' && ctx.Err() != nil {
				err = bufferedDest.Flush()
				if err != nil {
					logger.Error("flush", "error", err)
				}
				return
			}
		}
	}

	go relay(serverConn, clientConn, "client")
	go relay(clientConn, serverConn, "server")

	for range 2 {
		<-done
	}
}
