package main

import (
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

func handle(clientConn net.Conn) {
	start := time.Now()
	defer func() {
		log.Printf("connection %v closed after %v", clientConn.RemoteAddr(), time.Since(start))
	}()

	defer clientConn.Close()

	log.Printf("incoming user's address: %v", clientConn.RemoteAddr())

	maxSSLRequests := 3

	var packet []byte
	var code uint32
	var err error
outer:
	for {
		code, packet, err = protocol.ReadStartup(clientConn)
		if err != nil {
			log.Printf("error reading startup message: %v", err)
			return
		}

		switch code {
		case protocol.GSSEncRequestCode, protocol.SSLRequestCode:
			if maxSSLRequests == 0 {
				log.Printf("maximum SSLRequest/GSSEncRequest connection reached")
				return
			}
			_, err := clientConn.Write([]byte{'N'})
			if err != nil {
				log.Printf("error copying to client connection: %v", err)
				return
			}
			maxSSLRequests--
		case protocol.CancelRequestCode:
			log.Printf("not supported: %v", code)
			return
		case protocol.Protocol3:
			break outer
		default:
			log.Printf("unknown code: %v", code)
			return
		}
	}

	params := protocol.ParseStartupParams(packet)
	log.Printf("user: %v, database: %v", params["user"], params["database"])

	serverConn, err := net.Dial("tcp", "localhost:5432")
	if err != nil {
		log.Printf("error dialing to a service: %v", err)
		return
	}
	defer serverConn.Close()

	_, err = serverConn.Write(packet)
	if err != nil {
		log.Printf("error copying to server connection: %v", err)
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

	go copyAndClose(serverConn, clientConn)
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
