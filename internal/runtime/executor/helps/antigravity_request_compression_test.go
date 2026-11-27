package helps

import (
	"bytes"
	"compress/gzip"
	"io"
	"strings"
	"testing"
)

func TestGzipAntigravityRequestBodyRoundTrips(t *testing.T) {
	plain := []byte(strings.Repeat("compressible payload ", 256))

	compressed, ok := GzipAntigravityRequestBody(plain)
	if !ok {
		t.Fatal("expected a compressible payload to be compressed")
	}
	if len(compressed) >= len(plain) {
		t.Fatalf("compressed length = %d, want fewer than %d", len(compressed), len(plain))
	}
	reader, errReader := gzip.NewReader(bytes.NewReader(compressed))
	if errReader != nil {
		t.Fatalf("new gzip reader error: %v", errReader)
	}
	decoded, errRead := io.ReadAll(reader)
	if errRead != nil {
		t.Fatalf("decompress error: %v", errRead)
	}
	if !bytes.Equal(decoded, plain) {
		t.Fatal("decompressed payload differs from the original")
	}
}

func TestGzipAntigravityRequestBodyKeepsPayloadWhenNotSmaller(t *testing.T) {
	if compressed, ok := GzipAntigravityRequestBody([]byte(`{}`)); ok || compressed != nil {
		t.Fatalf("GzipAntigravityRequestBody(tiny) = (%d bytes, %t), want (nil, false)", len(compressed), ok)
	}
}
