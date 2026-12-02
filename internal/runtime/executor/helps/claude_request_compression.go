package helps

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	log "github.com/sirupsen/logrus"
)

// NOTE: Anthropic error bodies are tiny; the cap only guards against a middlebox returning a large page.
const claudeGzipRefusalPeekBytes = 64 << 10

type peekedBody struct {
	io.Reader
	io.Closer
}

// ClaudeRefusedGzipRequest reports whether resp refuses the gzip request
// encoding rather than the request itself. It matches what Claude Code resends
// uncompressed: 415, a 400/403 that carries no Anthropic request-id (a middlebox
// answered), or a 400 saying the request body is not valid JSON. Any other error
// is a real API answer and must not be resent. resp.Body stays readable.
func ClaudeRefusedGzipRequest(resp *http.Response) bool {
	switch resp.StatusCode {
	case http.StatusUnsupportedMediaType:
		return true
	case http.StatusBadRequest, http.StatusForbidden:
		if resp.Header.Get("request-id") == "" {
			return true
		}
		return resp.StatusCode == http.StatusBadRequest && claudeBodyReportsInvalidJSON(resp)
	}
	return false
}

func claudeBodyReportsInvalidJSON(resp *http.Response) bool {
	raw, errRead := io.ReadAll(io.LimitReader(resp.Body, claudeGzipRefusalPeekBytes))
	resp.Body = peekedBody{Reader: io.MultiReader(bytes.NewReader(raw), resp.Body), Closer: resp.Body}
	if errRead != nil {
		return false
	}
	decoded, errDecode := DecodeResponseBody(io.NopCloser(bytes.NewReader(raw)), resp.Header)
	if errDecode != nil {
		return false
	}
	text, errText := io.ReadAll(decoded)
	if errClose := decoded.Close(); errClose != nil {
		log.Errorf("claude gzip request: close decoded error body error: %v", errClose)
	}
	if errText != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(text)), "not valid json")
}
