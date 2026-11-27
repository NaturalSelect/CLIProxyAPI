package helps

import (
	"bytes"
	"compress/gzip"
)

// NOTE: Antigravity accepts identity and gzip request encodings only; zstd gets HTTP 415.
func GzipAntigravityRequestBody(payload []byte) ([]byte, bool) {
	var buf bytes.Buffer
	writer, errNew := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if errNew != nil {
		return nil, false
	}
	if _, errWrite := writer.Write(payload); errWrite != nil {
		return nil, false
	}
	if errClose := writer.Close(); errClose != nil {
		return nil, false
	}
	if buf.Len() >= len(payload) {
		return nil, false
	}
	return buf.Bytes(), true
}
