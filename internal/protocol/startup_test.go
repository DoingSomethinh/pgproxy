package protocol

import (
	"bytes"
	"encoding/binary"
	"maps"
	"testing"
)

// buildStartup builds a start-up packet: [length][code][payload].
func buildStartup(code uint32, payload []byte) []byte {
	packet := make([]byte, 8, 8+len(payload))
	binary.BigEndian.PutUint32(packet[0:4], uint32(8+len(payload)))
	binary.BigEndian.PutUint32(packet[4:8], code)
	return append(packet, payload...)
}

func TestReadStartup(t *testing.T) {
	startup := buildStartup(Protocol3, []byte("user\x00postgres\x00database\x00postgres\x00\x00"))

	tests := []struct {
		name       string
		input      []byte
		wantCode   uint32
		wantPacket []byte
		wantErr    bool
	}{
		{
			name:       "An SSLRequest",
			input:      buildStartup(SSLRequestCode, nil),
			wantCode:   SSLRequestCode,
			wantPacket: buildStartup(SSLRequestCode, nil),
		},
		{
			name:       "A StartupMessage with params",
			input:      startup,
			wantCode:   Protocol3,
			wantPacket: startup,
		},
		{
			name:    "A length smaller than 8",
			input:   []byte{0, 0, 0, 4},
			wantErr: true,
		},
		{
			// 20,000 = 0x4E20, over the 10,000 limit
			name:    "A length bigger than the max",
			input:   []byte{0, 0, 0x4E, 0x20},
			wantErr: true,
		},
		{
			name:    "A header cut off in middle",
			input:   []byte{0, 0},
			wantErr: true,
		},
		{
			name:    "A body cut off in middle",
			input:   startup[:12],
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, packet, err := ReadStartup(bytes.NewReader(tc.input))

			if tc.wantErr {
				if err == nil {
					t.Error("expected error, got none")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if code != tc.wantCode {
				t.Errorf("code differ: got %d, want %d", code, tc.wantCode)
			}
			if !bytes.Equal(packet, tc.wantPacket) {
				t.Errorf("packet differ: got % x, want % x", packet, tc.wantPacket)
			}
		})
	}
}

func TestParseStartupParams(t *testing.T) {
	tests := []struct {
		name       string
		payload    []byte
		wantParams map[string]string
	}{
		{
			name:    "User and database",
			payload: []byte("user\x00postgres\x00database\x00mydb\x00\x00"),
			wantParams: map[string]string{
				"user":     "postgres",
				"database": "mydb",
			},
		},
		{
			name:       "No params",
			payload:    []byte("\x00"),
			wantParams: map[string]string{},
		},
		{
			name:    "Junk after the terminator is ignored",
			payload: []byte("user\x00postgres\x00\x00database\x00secret\x00"),
			wantParams: map[string]string{
				"user": "postgres",
			},
		},
		{
			name:       "A key with no value does not panic",
			payload:    []byte("user"),
			wantParams: map[string]string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseStartupParams(buildStartup(Protocol3, tc.payload))

			if !maps.Equal(got, tc.wantParams) {
				t.Errorf("params differ: got %v, want %v", got, tc.wantParams)
			}
		})
	}
}
