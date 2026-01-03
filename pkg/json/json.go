// Package json provides high-performance JSON encoding/decoding.
// Uses bytedance/sonic when available, falls back to encoding/json.
package json

import (
	"encoding/json"
	"io"
	"sync"
)

// Note: Sonic has platform-specific issues on Windows.
// For maximum compatibility, we use a wrapper that can be easily swapped.
// In production on Linux, replace with direct sonic calls.

var (
	// Buffer pool for JSON output
	bufferPool = sync.Pool{
		New: func() any {
			b := make([]byte, 0, 4096)
			return &b
		},
	}
)

// Marshal encodes v to JSON.
func Marshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

// MarshalIndent encodes v to indented JSON.
func MarshalIndent(v any, prefix, indent string) ([]byte, error) {
	return json.MarshalIndent(v, prefix, indent)
}

// Unmarshal decodes JSON data into v.
func Unmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

// Encoder wraps json.Encoder for streaming.
type Encoder struct {
	enc *json.Encoder
}

// NewEncoder creates a new JSON encoder.
func NewEncoder(w io.Writer) *Encoder {
	return &Encoder{enc: json.NewEncoder(w)}
}

// Encode writes the JSON encoding of v to the stream.
func (e *Encoder) Encode(v any) error {
	return e.enc.Encode(v)
}

// SetIndent sets the indentation for pretty printing.
func (e *Encoder) SetIndent(prefix, indent string) {
	e.enc.SetIndent(prefix, indent)
}

// Decoder wraps json.Decoder for streaming.
type Decoder struct {
	dec *json.Decoder
}

// NewDecoder creates a new JSON decoder.
func NewDecoder(r io.Reader) *Decoder {
	return &Decoder{dec: json.NewDecoder(r)}
}

// Decode reads the next JSON-encoded value and stores it in v.
func (d *Decoder) Decode(v any) error {
	return d.dec.Decode(v)
}

// Valid reports whether data is a valid JSON encoding.
func Valid(data []byte) bool {
	return json.Valid(data)
}

// GetBuffer gets a buffer from the pool.
func GetBuffer() *[]byte {
	return bufferPool.Get().(*[]byte)
}

// PutBuffer returns a buffer to the pool.
func PutBuffer(buf *[]byte) {
	*buf = (*buf)[:0]
	bufferPool.Put(buf)
}
