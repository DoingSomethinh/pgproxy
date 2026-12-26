package protocol

import (
	"encoding/binary"
	"fmt"
	"io"
	"slices"
)

const (
	headerLength     = 5       // type (1) + length (4)
	minMessageLength = 4       // the length counts itself
	maxMessageLength = 1 << 30 // 1 GB
)

// ReadMessage reads one message: [type][length][body].
// The length counts itself and the body, but not the type byte.
func ReadMessage(r io.Reader) (msgType byte, body []byte, err error) {
	header := make([]byte, headerLength)
	if _, err := io.ReadFull(r, header); err != nil {
		return 0, nil, fmt.Errorf("read header: %w", err)
	}

	msgType = header[0]
	length := binary.BigEndian.Uint32(header[1:])
	if length < minMessageLength {
		return 0, nil, fmt.Errorf("message length too small: %d", length)
	}
	if length > maxMessageLength {
		return 0, nil, fmt.Errorf("message length too large: %d", length)
	}

	body = make([]byte, length-minMessageLength)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, fmt.Errorf("read body: %w", err)
	}

	return msgType, body, nil
}

// WriteMessage writes one message: [type][length][body], in a single Write.
func WriteMessage(w io.Writer, msgType byte, body []byte) error {
	header := make([]byte, headerLength)
	header[0] = msgType
	binary.BigEndian.PutUint32(header[1:], uint32(len(body)+minMessageLength))

	if _, err := w.Write(slices.Concat(header, body)); err != nil {
		return fmt.Errorf("write message: %w", err)
	}

	return nil
}
