package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"runtime"
	"time"

	"github.com/DoingSomethinh/pgproxy/internal/protocol"
)

func logGoRoutineCount() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		log.Printf("number of go-routines currently existing: %d", runtime.NumGoroutine())
	}
}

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

func handle(clientConn net.Conn) {
	start := time.Now()
	defer func() {
		log.Printf("connection %v closed after %v", clientConn.RemoteAddr(), time.Since(start))
	}()

	defer clientConn.Close()

	log.Printf("incoming connection from %v", clientConn.RemoteAddr())

	startupMessage, err := readStartupMessage(clientConn)
	if err != nil {
		log.Printf("startup failed: %v", err)
		return
	}

	params := protocol.ParseStartupParams(startupMessage)
	log.Printf("user: %v, database: %v", params["user"], params["database"])

	serverConn, err := net.Dial("tcp", "localhost:5432")
	if err != nil {
		log.Printf("dial postgres: %v", err)
		return
	}
	defer serverConn.Close()

	if _, err := serverConn.Write(startupMessage); err != nil {
		log.Printf("forward startup to postgres: %v", err)
		return
	}

	done := make(chan struct{})
	writeToDone := func() {
		done <- struct{}{}
	}

	copyAndClose := func(dest, src net.Conn) {
		defer writeToDone()

		defer src.Close()
		defer dest.Close()

		io.Copy(dest, src)
	}
	clientToServer := func(dest, src net.Conn) {
		defer writeToDone()

		defer src.Close()
		defer dest.Close()

		for {
			msgType, body, err := protocol.ReadMessage(src)
			if err != nil {
				if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
					log.Printf("read message: %v", err)
				}
				return
			}

			log.Printf("message type: %c", msgType)

			err = protocol.WriteMessage(dest, msgType, body)
			if err != nil {
				log.Printf("write message: %v", err)
				return
			}
		}
	}

	go clientToServer(serverConn, clientConn)
	go copyAndClose(clientConn, serverConn)

	for range 2 {
		<-done
	}
}

func main() {
	log.Print("pgproxy starting")
	go logGoRoutineCount()

	listener, err := net.Listen("tcp", ":6432")
	if err != nil {
		log.Fatalf("error listening on the address: %v", err)
	}

	for {
		clientConn, err := listener.Accept()
		if err != nil {
			log.Printf("error accepting connection: %v", err)
			continue
		}

		go handle(clientConn)
	}
}
