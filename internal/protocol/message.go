package protocol

import (
	"encoding/binary"
	"fmt"
	"io"
	"slices"
)

const maxMessageLength = 1 << 30 // Maximum 1 GB

func ReadMessage(r io.Reader) (msgType byte, body []byte, err error) {
	typeAndLengthPart := make([]byte, 5)
	_, err = io.ReadFull(r, typeAndLengthPart)
	if err != nil {
		return 0, nil, fmt.Errorf("read header: %w", err)
	}

	msgType = typeAndLengthPart[0]
	totalLength := binary.BigEndian.Uint32(typeAndLengthPart[1:])

	if totalLength < 4 {
		return 0, nil, fmt.Errorf("length less than minimum: %d", totalLength)
	}
	if totalLength > maxMessageLength {
		return 0, nil, fmt.Errorf("length greater than maximum: %d", totalLength)
	}

	body = make([]byte, totalLength-4)
	_, err = io.ReadFull(r, body)
	if err != nil {
		return 0, nil, fmt.Errorf("read body: %w", err)
	}

	return msgType, body, nil
}

func WriteMessage(w io.Writer, msgType byte, body []byte) error {
	header := make([]byte, 5)

	header[0] = msgType
	binary.BigEndian.PutUint32(header[1:], uint32(len(body)+4))

	_, err := w.Write(slices.Concat(header, body))
	if err != nil {
		return fmt.Errorf("error writing data: %w", err)
	}

	return nil
}
