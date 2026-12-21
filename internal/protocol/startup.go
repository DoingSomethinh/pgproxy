package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
)

const (
	CancelRequestCode = (1234 << 16) | 5678
	SSLRequestCode    = (1234 << 16) | 5679
	GSSEncRequestCode = (1234 << 16) | 5680
	Protocol3         = 3 << 16
)

const (
	minStartupLength = 8
	maxStartupLength = 10_000
)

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
