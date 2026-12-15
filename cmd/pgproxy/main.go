package main

import (
	"log"
	"net"
)

func handle(conn net.Conn) {
	defer conn.Close()

	log.Printf("incoming user's address: %v", conn.RemoteAddr())
}

func main() {
	log.Print("pgproxy starting")

	listener, err := net.Listen("tcp", ":6432")
	if err != nil {
		log.Fatalf("error listening on the address: %v", err)
	}

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("error accepting connection: %v", err)
			continue
		}

		go handle(conn)
	}
}
