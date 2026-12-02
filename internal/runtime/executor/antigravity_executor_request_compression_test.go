package executor

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

type capturedAntigravityRequest struct {
	encoding      string
	authorization string
	wireBytes     int
	body          []byte
}

func antigravityCompressionPayload(repeats int) []byte {
	return []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"` +
		strings.Repeat("compressible payload ", repeats) + `"}]}],"generationConfig":{"maxOutputTokens":32}}}`)
}

func antigravityCompressionConfig(minBytes int) *config.Config {
	cfg := &config.Config{}
	cfg.Antigravity.UpstreamRequestCompression = true
	cfg.Antigravity.UpstreamRequestCompressionMinBytes = minBytes
	return cfg
}

// newAntigravityCaptureServer answers the nth request with statuses[n] (200 once exhausted) and records what arrived.
func newAntigravityCaptureServer(t *testing.T, statuses ...int) (*httptest.Server, func() []capturedAntigravityRequest) {
	t.Helper()
	var (
		mu       sync.Mutex
		captured []capturedAntigravityRequest
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wire, errWire := io.ReadAll(r.Body)
		if errWire != nil {
			t.Errorf("read server request body error: %v", errWire)
		}
		entry := capturedAntigravityRequest{
			encoding:      r.Header.Get("Content-Encoding"),
			authorization: r.Header.Get("Authorization"),
			wireBytes:     len(wire),
			body:          wire,
		}
		if entry.encoding == "gzip" {
			reader, errReader := gzip.NewReader(bytes.NewReader(wire))
			if errReader != nil {
				t.Errorf("new gzip reader error: %v", errReader)
			} else if decoded, errDecode := io.ReadAll(reader); errDecode != nil {
				t.Errorf("decompress request body error: %v", errDecode)
			} else {
				entry.body = decoded
			}
		}
		mu.Lock()
		index := len(captured)
		captured = append(captured, entry)
		mu.Unlock()
		status := http.StatusOK
		if index < len(statuses) {
			status = statuses[index]
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"totalTokens":42}`))
	}))
	t.Cleanup(server.Close)
	return server, func() []capturedAntigravityRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]capturedAntigravityRequest(nil), captured...)
	}
}

func newAntigravityCompressionRequest(t *testing.T, url string, plain []byte) *http.Request {
	t.Helper()
	req, errRequest := http.NewRequestWithContext(t.Context(), http.MethodPost, url, bytes.NewReader(plain))
	if errRequest != nil {
		t.Fatalf("new request error: %v", errRequest)
	}
	req.Header.Set("Authorization", "Bearer token")
	req.Header.Set("Content-Type", "application/json")
	return req
}

func closeAntigravityCompressionResponse(t *testing.T, resp *http.Response) {
	t.Helper()
	if errClose := resp.Body.Close(); errClose != nil {
		t.Errorf("close response body error: %v", errClose)
	}
}

func TestAntigravitySendRequest_CompressesLargeBody(t *testing.T) {
	plain := antigravityCompressionPayload(512)
	server, captured := newAntigravityCaptureServer(t)

	resp, errDo := NewAntigravityExecutor(antigravityCompressionConfig(0)).
		sendAntigravityRequest(server.Client(), newAntigravityCompressionRequest(t, server.URL, plain))
	if errDo != nil {
		t.Fatalf("sendAntigravityRequest error: %v", errDo)
	}
	defer closeAntigravityCompressionResponse(t, resp)

	got := captured()
	if len(got) != 1 {
		t.Fatalf("attempts = %d, want 1", len(got))
	}
	if got[0].encoding != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got[0].encoding)
	}
	if got[0].wireBytes >= len(plain) {
		t.Fatalf("wire bytes = %d, want fewer than plain %d", got[0].wireBytes, len(plain))
	}
	if !bytes.Equal(got[0].body, plain) {
		t.Fatal("decompressed body differs from the plain payload")
	}
	if got[0].authorization != "Bearer token" {
		t.Fatalf("Authorization = %q, want preserved", got[0].authorization)
	}
}

func TestAntigravitySendRequest_UsesConfiguredCompressionLevel(t *testing.T) {
	cfg := antigravityCompressionConfig(0)
	cfg.Antigravity.UpstreamRequestCompressionLevel = gzip.BestCompression
	var wire []byte
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var errRead error
		wire, errRead = io.ReadAll(req.Body)
		if errRead != nil {
			t.Errorf("read request body error: %v", errRead)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}

	resp, errDo := NewAntigravityExecutor(cfg).
		sendAntigravityRequest(client, newAntigravityCompressionRequest(t, "https://antigravity.example/v1", antigravityCompressionPayload(512)))
	if errDo != nil {
		t.Fatalf("sendAntigravityRequest error: %v", errDo)
	}
	defer closeAntigravityCompressionResponse(t, resp)

	// NOTE: The gzip header's XFL byte records BestCompression as 2 and BestSpeed as 4.
	if len(wire) < 9 || wire[8] != 2 {
		t.Fatalf("gzip header = %v, want the BestCompression marker", wire[:min(len(wire), 10)])
	}
}

func TestAntigravitySendRequest_LeavesBodyPlain(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *config.Config
		payload []byte
	}{
		{name: "disabled", cfg: &config.Config{}, payload: antigravityCompressionPayload(512)},
		{name: "below default threshold", cfg: antigravityCompressionConfig(0), payload: antigravityCompressionPayload(1)},
		{name: "below configured threshold", cfg: antigravityCompressionConfig(1 << 20), payload: antigravityCompressionPayload(512)},
		{name: "nil config", cfg: nil, payload: antigravityCompressionPayload(512)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, captured := newAntigravityCaptureServer(t)

			resp, errDo := NewAntigravityExecutor(tt.cfg).
				sendAntigravityRequest(server.Client(), newAntigravityCompressionRequest(t, server.URL, tt.payload))
			if errDo != nil {
				t.Fatalf("sendAntigravityRequest error: %v", errDo)
			}
			defer closeAntigravityCompressionResponse(t, resp)

			got := captured()
			if len(got) != 1 {
				t.Fatalf("attempts = %d, want 1", len(got))
			}
			if got[0].encoding != "" {
				t.Fatalf("Content-Encoding = %q, want empty", got[0].encoding)
			}
			if !bytes.Equal(got[0].body, tt.payload) {
				t.Fatal("body differs from the plain payload")
			}
		})
	}
}

func TestAntigravitySendRequest_RetriesPlainBodyOnRejection(t *testing.T) {
	plain := antigravityCompressionPayload(512)
	for _, status := range []int{http.StatusBadRequest, http.StatusUnsupportedMediaType} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server, captured := newAntigravityCaptureServer(t, status)

			resp, errDo := NewAntigravityExecutor(antigravityCompressionConfig(0)).
				sendAntigravityRequest(server.Client(), newAntigravityCompressionRequest(t, server.URL, plain))
			if errDo != nil {
				t.Fatalf("sendAntigravityRequest error: %v", errDo)
			}
			defer closeAntigravityCompressionResponse(t, resp)

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", resp.StatusCode)
			}
			got := captured()
			if len(got) != 2 {
				t.Fatalf("attempts = %d, want 2", len(got))
			}
			if got[0].encoding != "gzip" {
				t.Fatalf("first Content-Encoding = %q, want gzip", got[0].encoding)
			}
			if got[1].encoding != "" {
				t.Fatalf("retry Content-Encoding = %q, want empty", got[1].encoding)
			}
			if !bytes.Equal(got[1].body, plain) {
				t.Fatal("retried body differs from the plain payload")
			}
			if got[1].authorization != "Bearer token" {
				t.Fatalf("retry Authorization = %q, want preserved", got[1].authorization)
			}
		})
	}
}

func TestAntigravitySendRequest_DoesNotRetryOtherStatusCodes(t *testing.T) {
	plain := antigravityCompressionPayload(512)
	server, captured := newAntigravityCaptureServer(t, http.StatusInternalServerError)

	resp, errDo := NewAntigravityExecutor(antigravityCompressionConfig(0)).
		sendAntigravityRequest(server.Client(), newAntigravityCompressionRequest(t, server.URL, plain))
	if errDo != nil {
		t.Fatalf("sendAntigravityRequest error: %v", errDo)
	}
	defer closeAntigravityCompressionResponse(t, resp)

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
	if got := captured(); len(got) != 1 {
		t.Fatalf("attempts = %d, want 1", len(got))
	}
}

// Same-auth retries rebuild the request from the plain payload and clone the
// headers, so the send path must encode every attempt itself.
func TestAntigravityDoRequest_CompressesClonedRetryAttempt(t *testing.T) {
	plain := antigravityCompressionPayload(512)
	server, captured := newAntigravityCaptureServer(t)
	base := newAntigravityCompressionRequest(t, server.URL, plain)
	retry, errClone := helps.CloneAntigravityAttemptRequest(t.Context(), base, plain)
	if errClone != nil {
		t.Fatalf("CloneAntigravityAttemptRequest error: %v", errClone)
	}

	resp, errDo := NewAntigravityExecutor(antigravityCompressionConfig(0)).
		doAntigravityRequest(t.Context(), server.Client(), nil, retry, "gemini-3-flash")
	if errDo != nil {
		t.Fatalf("doAntigravityRequest error: %v", errDo)
	}
	defer closeAntigravityCompressionResponse(t, resp)

	got := captured()
	if len(got) != 1 {
		t.Fatalf("attempts = %d, want 1", len(got))
	}
	if got[0].encoding != "gzip" || !bytes.Equal(got[0].body, plain) {
		t.Fatalf("cloned attempt Content-Encoding = %q, body matches plain = %t; want gzip and true", got[0].encoding, bytes.Equal(got[0].body, plain))
	}
}

func TestAntigravityCountTokens_CompressesLargeBody(t *testing.T) {
	server, captured := newAntigravityCaptureServer(t)
	text := strings.Repeat("compressible payload ", 512)
	payload := []byte(`{"contents":[{"role":"user","parts":[{"text":"` + text + `"}]}]}`)

	_, errCount := NewAntigravityExecutor(antigravityCompressionConfig(0)).CountTokens(t.Context(), testAntigravityAuth(server.URL), cliproxyexecutor.Request{
		Model:   "gemini-3-flash",
		Payload: payload,
	}, cliproxyexecutor.Options{
		SourceFormat:   sdktranslator.FormatGemini,
		ResponseFormat: sdktranslator.FormatGemini,
	})
	if errCount != nil {
		t.Fatalf("CountTokens() error = %v", errCount)
	}

	got := captured()
	if len(got) != 1 {
		t.Fatalf("attempts = %d, want 1", len(got))
	}
	if got[0].encoding != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got[0].encoding)
	}
	if upstreamText := ojson.GetBytes(got[0].body, "request.contents.0.parts.0.text").String(); upstreamText != text {
		t.Fatalf("decompressed countTokens text differs from the request text; body=%s", got[0].body)
	}
}
