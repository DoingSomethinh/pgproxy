package main

import (
	"io"
	"log"
	"net"
)

func handle(clientConn net.Conn) {
	defer clientConn.Close()

	log.Printf("incoming user's address: %v", clientConn.RemoteAddr())

	serverConn, err := net.Dial("tcp", "localhost:5432")
	if err != nil {
		log.Printf("error dialing to a service: %v", err)
		return
	}
	defer serverConn.Close()

	go io.Copy(serverConn, clientConn)
	io.Copy(clientConn, serverConn)

}

func main() {
	log.Print("pgproxy starting")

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
