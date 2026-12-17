package main

import (
	"io"
	"log"
	"net"
	"runtime"
	"time"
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

	serverConn, err := net.Dial("tcp", "localhost:5432")
	if err != nil {
		log.Printf("error dialing to a service: %v", err)
		return
	}
	defer serverConn.Close()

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
