package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"slices"
)

const maxStartupLength = 10_000
const (
	SSLRequestCode    = (1234 << 16) | 5679
	GSSEncRequestCode = (1234 << 16) | 5680
	CancelRequestCode = (1234 << 16) | 5678
)
const Protocol3 = (3 << 16)

func ReadStartup(r io.Reader) (code uint32, packet []byte, err error) {
	header := make([]byte, 4)

	_, err = io.ReadFull(r, header)
	if err != nil {
		return 0, nil, fmt.Errorf("error while reading header: %w", err)
	}

	totalLength := binary.BigEndian.Uint32(header)
	if totalLength < 8 {
		return 0, nil, fmt.Errorf("length less than minimum: %d", totalLength)
	}
	if totalLength > maxStartupLength {
		return 0, nil, fmt.Errorf("length greater than maximum: %d", totalLength)
	}

	codeAndPayload := make([]byte, totalLength-4)
	_, err = io.ReadFull(r, codeAndPayload)
	if err != nil {
		return 0, nil, fmt.Errorf("error while reading body: %w", err)
	}

	packet = slices.Concat(header, codeAndPayload)

	return binary.BigEndian.Uint32(codeAndPayload[:4]), packet, nil
}

func ParseStartupParams(packet []byte) map[string]string {
	parsedParams := make(map[string]string)

	list := bytes.Split(packet[8:], []byte{0})

	for i := 0; i < len(list)-1; i += 2 {
		if len(list[i]) == 0 {
			break
		}

		parsedParams[string(list[i])] = string(list[i+1])
	}

	return parsedParams
}
