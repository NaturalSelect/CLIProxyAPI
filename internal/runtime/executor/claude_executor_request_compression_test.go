package executor

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

const claudeGzipTestMessagesURL = "https://api.anthropic.com/v1/messages?beta=true"

type claudeGzipSeenRequest struct {
	encoding      string
	contentLength int64
	header        http.Header
	wire          []byte
}

type claudeGzipReply struct {
	status  int
	header  http.Header
	body    string
	rawBody []byte
}

func claudeGzipTestPayload() []byte {
	return []byte(`{"model":"claude-opus-5","messages":[{"role":"user","content":"` +
		strings.Repeat("compressible payload ", 400) + `"}]}`)
}

func claudeGzipTestConfig(enabled bool, minBytes int) *config.Config {
	cfg := &config.Config{}
	cfg.Claude.UpstreamRequestCompression = enabled
	cfg.Claude.UpstreamRequestCompressionMinBytes = minBytes
	return cfg
}

// newClaudeGzipTestClient answers the nth request with replies[n] (a plain 200 once exhausted) and records what it received.
func newClaudeGzipTestClient(t *testing.T, replies ...claudeGzipReply) (*http.Client, *[]claudeGzipSeenRequest) {
	t.Helper()
	var seen []claudeGzipSeenRequest
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		wire, errRead := io.ReadAll(req.Body)
		if errRead != nil {
			t.Errorf("read request body error: %v", errRead)
		}
		seen = append(seen, claudeGzipSeenRequest{
			encoding:      req.Header.Get("Content-Encoding"),
			contentLength: req.ContentLength,
			header:        req.Header.Clone(),
			wire:          wire,
		})
		reply := claudeGzipReply{status: http.StatusOK, body: `{"ok":true}`}
		if len(seen) <= len(replies) {
			reply = replies[len(seen)-1]
		}
		header := reply.header.Clone()
		if header == nil {
			header = http.Header{}
		}
		body := []byte(reply.body)
		if reply.rawBody != nil {
			body = reply.rawBody
		}
		return &http.Response{StatusCode: reply.status, Header: header, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	return client, &seen
}

func newClaudeGzipTestRequest(t *testing.T, rawURL string, plain []byte) *http.Request {
	t.Helper()
	req, errNew := http.NewRequest(http.MethodPost, rawURL, bytes.NewReader(plain))
	if errNew != nil {
		t.Fatalf("new request error: %v", errNew)
	}
	req.Header.Set("Authorization", "Bearer token")
	req.Header.Set("Anthropic-Beta", "claude-code-20250219")
	return req
}

func gunzipClaudeTestBody(t *testing.T, compressed []byte) []byte {
	t.Helper()
	reader, errReader := gzip.NewReader(bytes.NewReader(compressed))
	if errReader != nil {
		t.Fatalf("new gzip reader error: %v", errReader)
	}
	decoded, errRead := io.ReadAll(reader)
	if errRead != nil {
		t.Fatalf("decompress error: %v", errRead)
	}
	return decoded
}

func gzipClaudeTestBody(t *testing.T, plain string) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	if _, errWrite := writer.Write([]byte(plain)); errWrite != nil {
		t.Fatalf("gzip write error: %v", errWrite)
	}
	if errClose := writer.Close(); errClose != nil {
		t.Fatalf("gzip close error: %v", errClose)
	}
	return buf.Bytes()
}

func TestDoClaudeUpstreamRequest_CompressesAnthropicBody(t *testing.T) {
	plain := claudeGzipTestPayload()
	client, seen := newClaudeGzipTestClient(t)

	resp, errDo := doClaudeUpstreamRequest(client, newClaudeGzipTestRequest(t, claudeGzipTestMessagesURL, plain), claudeGzipTestConfig(true, 0))
	if errDo != nil {
		t.Fatalf("doClaudeUpstreamRequest error: %v", errDo)
	}
	defer func() { _ = resp.Body.Close() }()

	if len(*seen) != 1 {
		t.Fatalf("attempts = %d, want 1", len(*seen))
	}
	got := (*seen)[0]
	if got.encoding != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got.encoding)
	}
	if got.contentLength != int64(len(got.wire)) || len(got.wire) >= len(plain) {
		t.Fatalf("ContentLength = %d for %d wire bytes (plain %d), want matching and smaller", got.contentLength, len(got.wire), len(plain))
	}
	if !bytes.Equal(gunzipClaudeTestBody(t, got.wire), plain) {
		t.Fatal("decompressed body differs from the plain payload")
	}
	if got.header.Get("Authorization") != "Bearer token" {
		t.Fatalf("Authorization = %q, want preserved", got.header.Get("Authorization"))
	}
	// NOTE: The wire-casing pass must run before the copy so the gzip request keeps the native header names.
	if len(got.header["anthropic-beta"]) == 0 {
		t.Fatalf("anthropic-beta casing lost on the gzip copy: %v", got.header)
	}
}

func TestDoClaudeUpstreamRequest_UsesConfiguredCompressionLevel(t *testing.T) {
	cfg := claudeGzipTestConfig(true, 0)
	cfg.Claude.UpstreamRequestCompressionLevel = gzip.BestCompression
	client, seen := newClaudeGzipTestClient(t)

	resp, errDo := doClaudeUpstreamRequest(client, newClaudeGzipTestRequest(t, claudeGzipTestMessagesURL, claudeGzipTestPayload()), cfg)
	if errDo != nil {
		t.Fatalf("doClaudeUpstreamRequest error: %v", errDo)
	}
	defer func() { _ = resp.Body.Close() }()

	// NOTE: The gzip header's XFL byte records BestCompression as 2 and BestSpeed as 4.
	if wire := (*seen)[0].wire; len(wire) < 9 || wire[8] != 2 {
		t.Fatalf("gzip header = %v, want the BestCompression marker", wire[:min(len(wire), 10)])
	}
}

func TestDoClaudeUpstreamRequest_LeavesBodyPlain(t *testing.T) {
	plain := claudeGzipTestPayload()
	tests := []struct {
		name string
		url  string
		cfg  *config.Config
	}{
		{name: "disabled", url: claudeGzipTestMessagesURL, cfg: claudeGzipTestConfig(false, 0)},
		{name: "nil config", url: claudeGzipTestMessagesURL, cfg: nil},
		{name: "custom gateway", url: "https://gateway.example.com/v1/messages", cfg: claudeGzipTestConfig(true, 0)},
		{name: "kimi coding endpoint", url: "https://api.kimi.com/coding/v1/messages", cfg: claudeGzipTestConfig(true, 0)},
		{name: "anthropic custom port", url: "https://api.anthropic.com:8443/v1/messages", cfg: claudeGzipTestConfig(true, 0)},
		{name: "anthropic over http", url: "http://api.anthropic.com/v1/messages", cfg: claudeGzipTestConfig(true, 0)},
		{name: "below configured threshold", url: claudeGzipTestMessagesURL, cfg: claudeGzipTestConfig(true, len(plain)+1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, seen := newClaudeGzipTestClient(t)

			resp, errDo := doClaudeUpstreamRequest(client, newClaudeGzipTestRequest(t, tt.url, plain), tt.cfg)
			if errDo != nil {
				t.Fatalf("doClaudeUpstreamRequest error: %v", errDo)
			}
			defer func() { _ = resp.Body.Close() }()

			if len(*seen) != 1 || (*seen)[0].encoding != "" || !bytes.Equal((*seen)[0].wire, plain) {
				t.Fatalf("seen = %d requests, first encoding %q; want one plain request", len(*seen), firstClaudeGzipEncoding(*seen))
			}
		})
	}
}

func TestDoClaudeUpstreamRequest_DefaultThresholdSkipsSmallBody(t *testing.T) {
	small := []byte(`{"model":"claude-opus-5","messages":[{"role":"user","content":"` + strings.Repeat("a", 1500) + `"}]}`)
	client, seen := newClaudeGzipTestClient(t)

	resp, errDo := doClaudeUpstreamRequest(client, newClaudeGzipTestRequest(t, claudeGzipTestMessagesURL, small), claudeGzipTestConfig(true, 0))
	if errDo != nil {
		t.Fatalf("doClaudeUpstreamRequest error: %v", errDo)
	}
	defer func() { _ = resp.Body.Close() }()

	if len(*seen) != 1 || (*seen)[0].encoding != "" {
		t.Fatalf("a %d byte body must stay plain under the 4096 byte default; first encoding %q", len(small), firstClaudeGzipEncoding(*seen))
	}
}

func TestDoClaudeUpstreamRequest_ResendsPlainWhenGzipRefused(t *testing.T) {
	plain := claudeGzipTestPayload()
	anthropicHeader := http.Header{"Request-Id": {"req_123"}}
	invalidJSON := `{"type":"error","error":{"type":"invalid_request_error","message":"The request body is not valid JSON: invalid character"}}`
	tests := []struct {
		name  string
		reply claudeGzipReply
	}{
		{name: "415", reply: claudeGzipReply{status: http.StatusUnsupportedMediaType, header: anthropicHeader}},
		{name: "400 from a middlebox", reply: claudeGzipReply{status: http.StatusBadRequest, body: "Bad Request"}},
		{name: "403 from a middlebox", reply: claudeGzipReply{status: http.StatusForbidden, body: "Forbidden"}},
		{name: "400 saying the body is not valid JSON", reply: claudeGzipReply{status: http.StatusBadRequest, header: anthropicHeader, body: invalidJSON}},
		{name: "400 not valid JSON in a gzip error body", reply: claudeGzipReply{
			status:  http.StatusBadRequest,
			header:  http.Header{"Request-Id": {"req_123"}, "Content-Encoding": {"gzip"}},
			rawBody: gzipClaudeTestBody(t, invalidJSON),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, seen := newClaudeGzipTestClient(t, tt.reply)

			resp, errDo := doClaudeUpstreamRequest(client, newClaudeGzipTestRequest(t, claudeGzipTestMessagesURL, plain), claudeGzipTestConfig(true, 0))
			if errDo != nil {
				t.Fatalf("doClaudeUpstreamRequest error: %v", errDo)
			}
			defer func() { _ = resp.Body.Close() }()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want the plain resend's 200", resp.StatusCode)
			}
			if len(*seen) != 2 || (*seen)[0].encoding != "gzip" || (*seen)[1].encoding != "" {
				t.Fatalf("seen = %d requests (first %q, last %q), want a gzip attempt then a plain one", len(*seen), firstClaudeGzipEncoding(*seen), (*seen)[len(*seen)-1].encoding)
			}
			if !bytes.Equal((*seen)[1].wire, plain) || (*seen)[1].contentLength != int64(len(plain)) {
				t.Fatal("plain resend differs from the original payload")
			}
			if len((*seen)[1].header["anthropic-beta"]) == 0 || (*seen)[1].header.Get("Authorization") != "Bearer token" {
				t.Fatalf("plain resend lost its headers: %v", (*seen)[1].header)
			}
		})
	}
}

func TestDoClaudeUpstreamRequest_KeepsRealAPIErrors(t *testing.T) {
	plain := claudeGzipTestPayload()
	anthropicHeader := http.Header{"Request-Id": {"req_123"}}
	ordinaryBadRequest := `{"type":"error","error":{"type":"invalid_request_error","message":"messages: at least one message is required"}}`
	tests := []struct {
		name  string
		reply claudeGzipReply
		body  string
	}{
		{name: "ordinary 400", reply: claudeGzipReply{status: http.StatusBadRequest, header: anthropicHeader, body: ordinaryBadRequest}, body: ordinaryBadRequest},
		{name: "oversized 400", reply: claudeGzipReply{status: http.StatusBadRequest, header: anthropicHeader, body: strings.Repeat("x", 200<<10)}, body: strings.Repeat("x", 200<<10)},
		{name: "403 from Anthropic", reply: claudeGzipReply{status: http.StatusForbidden, header: anthropicHeader, body: "permission_error"}, body: "permission_error"},
		{name: "429", reply: claudeGzipReply{status: http.StatusTooManyRequests, header: anthropicHeader, body: "rate_limit_error"}, body: "rate_limit_error"},
		{name: "500", reply: claudeGzipReply{status: http.StatusInternalServerError, body: "boom"}, body: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, seen := newClaudeGzipTestClient(t, tt.reply)

			resp, errDo := doClaudeUpstreamRequest(client, newClaudeGzipTestRequest(t, claudeGzipTestMessagesURL, plain), claudeGzipTestConfig(true, 0))
			if errDo != nil {
				t.Fatalf("doClaudeUpstreamRequest error: %v", errDo)
			}
			defer func() { _ = resp.Body.Close() }()

			if resp.StatusCode != tt.reply.status || len(*seen) != 1 {
				t.Fatalf("status = %d after %d attempts, want %d after 1", resp.StatusCode, len(*seen), tt.reply.status)
			}
			body, errRead := io.ReadAll(resp.Body)
			if errRead != nil {
				t.Fatalf("read response body error: %v", errRead)
			}
			if string(body) != tt.body {
				t.Fatalf("response body = %d bytes, want the original %d bytes intact", len(body), len(tt.body))
			}
		})
	}
}

// Every Claude request path must hand its config to the send boundary; passing
// nil would silently turn the option off for that path.
func TestClaudeExecutorSendBoundaryReceivesConfig(t *testing.T) {
	for _, name := range []string{"claude_executor_execute.go", "claude_executor_stream.go", "claude_executor_tokens.go"} {
		src, errRead := os.ReadFile(name)
		if errRead != nil {
			t.Fatalf("read %s: %v", name, errRead)
		}
		if !strings.Contains(string(src), "doClaudeUpstreamRequest(httpClient, httpReq, e.cfg)") {
			t.Errorf("%s does not pass e.cfg to doClaudeUpstreamRequest", name)
		}
	}
}

func firstClaudeGzipEncoding(seen []claudeGzipSeenRequest) string {
	if len(seen) == 0 {
		return ""
	}
	return seen[0].encoding
}
