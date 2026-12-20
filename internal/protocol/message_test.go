package protocol

import (
	"bytes"
	"slices"
	"testing"
)

func TestReadMessage(t *testing.T) {
	tests := []struct {
		name     string
		input    []byte
		wantType byte
		wantBody []byte
		wantErr  bool
	}{
		{
			name:     "A normal message",
			input:    append([]byte{'Q', 0, 0, 0, 13}, "select 1\x00"...),
			wantType: 'Q',
			wantBody: []byte("select 1\x00"),
			wantErr:  false,
		},
		{
			name:     "An empty body",
			input:    []byte{'Z', 0, 0, 0, 4},
			wantType: 'Z',
			wantBody: []byte{},
		},
		{
			name:    "A message cut off in middle",
			input:   append([]byte{'Q', 0, 0, 0, 13}, "sel"...),
			wantErr: true,
		},
		{
			name:    "A header cut off in middle",
			input:   []byte{'Q', 0, 0},
			wantErr: true,
		},
		{
			name:    "A length smaller than 4",
			input:   []byte{'Q', 0, 0, 0, 2},
			wantErr: true,
		},
		{
			// 2,000,000,000 = 0x77359400. Must be rejected before allocating.
			name:    "A huge length",
			input:   []byte{'Q', 0x77, 0x35, 0x94, 0x00},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			msgType, body, err := ReadMessage(bytes.NewReader(tc.input))

			if tc.wantErr {
				if err == nil {
					t.Error("expected error, got none")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if msgType != tc.wantType {
				t.Errorf("message type differ: got %q, want %q", msgType, tc.wantType)
			}
			if !slices.Equal(body, tc.wantBody) {
				t.Errorf("body differ: got %q, want %q", body, tc.wantBody)
			}

		})
	}
}

func TestWriteMessage(t *testing.T) {
	tests := []struct {
		name      string
		msgType   byte
		body      []byte
		wantBytes []byte
	}{
		{
			name:      "A normal message",
			msgType:   'Q',
			body:      []byte("select 1\x00"),
			wantBytes: append([]byte{'Q', 0, 0, 0, 13}, "select 1\x00"...),
		},
		{
			name:      "An empty body",
			msgType:   'X',
			body:      []byte{},
			wantBytes: []byte{'X', 0, 0, 0, 4},
		},
		{
			name:      "A one-byte body",
			msgType:   'Z',
			body:      []byte{'I'},
			wantBytes: []byte{'Z', 0, 0, 0, 5, 'I'},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WriteMessage(&buf, tc.msgType, tc.body); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !bytes.Equal(buf.Bytes(), tc.wantBytes) {
				t.Errorf("bytes differ: got % x, want % x", buf.Bytes(), tc.wantBytes)
			}
		})
	}
}

func TestRoundTrip(t *testing.T) {
	tests := []struct {
		name    string
		msgType byte
		body    []byte
	}{
		{name: "query", msgType: 'Q', body: []byte("select 1\x00")},
		{name: "empty body", msgType: 'X', body: []byte{}},
		{name: "ready for query", msgType: 'Z', body: []byte{'I'}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WriteMessage(&buf, tc.msgType, tc.body); err != nil {
				t.Fatalf("write: unexpected error: %v", err)
			}

			msgType, body, err := ReadMessage(&buf)
			if err != nil {
				t.Fatalf("read: unexpected error: %v", err)
			}
			if msgType != tc.msgType {
				t.Errorf("message type differ: got %q, want %q", msgType, tc.msgType)
			}
			if !slices.Equal(body, tc.body) {
				t.Errorf("body differ: got %q, want %q", body, tc.body)
			}
		})
	}
}
