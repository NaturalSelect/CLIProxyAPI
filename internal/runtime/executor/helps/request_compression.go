package helps

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"

	log "github.com/sirupsen/logrus"
)

// NOTE: Bounds how much of a refusal body is read so the keep-alive connection can be reused.
const gzipRefusalDrainBytes = 64 << 10

// GzipRequestBody gzips payload at level and reports whether the result is
// strictly smaller than payload.
func GzipRequestBody(payload []byte, level int) ([]byte, bool) {
	var buf bytes.Buffer
	writer, errNew := gzip.NewWriterLevel(&buf, level)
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

// DoWithGzipFallback sends a gzip-encoded copy of req and, when refused reports
// that the upstream rejected the encoding, discards that response and sends req
// unchanged. Bodies below minBytes, or that gzip would not shrink, are sent as-is.
// NOTE: Call it only after payload finalization; req is never consumed, so it stays valid for the plain resend.
func DoWithGzipFallback(client *http.Client, req *http.Request, minBytes, level int, refused func(*http.Response) bool) (*http.Response, error) {
	gzipReq := gzipRequestCopy(req, minBytes, level)
	if gzipReq == nil {
		return client.Do(req)
	}
	resp, errDo := client.Do(gzipReq)
	if errDo != nil || !refused(resp) {
		return resp, errDo
	}
	discardResponse(resp)
	return client.Do(req)
}

func gzipRequestCopy(req *http.Request, minBytes, level int) *http.Request {
	if req.GetBody == nil || req.ContentLength < int64(minBytes) {
		return nil
	}
	body, errBody := req.GetBody()
	if errBody != nil {
		return nil
	}
	plain, errRead := io.ReadAll(body)
	if errClose := body.Close(); errClose != nil {
		log.Errorf("gzip request: close request body copy error: %v", errClose)
	}
	if errRead != nil {
		return nil
	}
	compressed, ok := GzipRequestBody(plain, level)
	if !ok {
		return nil
	}
	gzipReq := req.Clone(req.Context())
	gzipReq.Body = io.NopCloser(bytes.NewReader(compressed))
	gzipReq.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(compressed)), nil
	}
	gzipReq.ContentLength = int64(len(compressed))
	gzipReq.Header.Set("Content-Encoding", "gzip")
	return gzipReq
}

func discardResponse(resp *http.Response) {
	if _, errDrain := io.Copy(io.Discard, io.LimitReader(resp.Body, gzipRefusalDrainBytes)); errDrain != nil {
		log.Debugf("gzip request: drain refusal body error: %v", errDrain)
	}
	if errClose := resp.Body.Close(); errClose != nil {
		log.Errorf("gzip request: close refusal body error: %v", errClose)
	}
}
