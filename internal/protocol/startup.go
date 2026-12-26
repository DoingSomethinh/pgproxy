package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
)

// Codes in the first packet a client sends. The special requests use fake
// protocol versions (1234.5678 and up). Protocol3 is version 3.0.
const (
	CancelRequestCode = (1234 << 16) | 5678
	SSLRequestCode    = (1234 << 16) | 5679
	GSSEncRequestCode = (1234 << 16) | 5680
	Protocol3         = 3 << 16
)

const (
	minStartupLength = 8      // length (4) + code (4)
	maxStartupLength = 10_000 // the client has not logged in yet, so keep this small
)

// ReadStartup reads one start-up packet: [length][code][payload], with no type byte.
// It returns the code and the whole packet, so the packet can be forwarded unchanged.
func ReadStartup(r io.Reader) (code uint32, packet []byte, err error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(r, header); err != nil {
		return 0, nil, fmt.Errorf("read startup header: %w", err)
	}

	length := binary.BigEndian.Uint32(header)
	if length < minStartupLength {
		return 0, nil, fmt.Errorf("startup length too small: %d", length)
	}
	if length > maxStartupLength {
		return 0, nil, fmt.Errorf("startup length too large: %d", length)
	}

	packet = make([]byte, length)
	copy(packet, header)
	if _, err := io.ReadFull(r, packet[4:]); err != nil {
		return 0, nil, fmt.Errorf("read startup body: %w", err)
	}

	return binary.BigEndian.Uint32(packet[4:8]), packet, nil
}

// ParseStartupParams reads the key\0value\0 pairs of a StartupMessage,
// stopping at the first empty key, which marks the end.
func ParseStartupParams(packet []byte) map[string]string {
	params := make(map[string]string)
	if len(packet) < minStartupLength {
		return params
	}

	fields := bytes.Split(packet[minStartupLength:], []byte{0})
	for i := 0; i < len(fields)-1; i += 2 {
		if len(fields[i]) == 0 {
			break
		}
		params[string(fields[i])] = string(fields[i+1])
	}

	return params
}
