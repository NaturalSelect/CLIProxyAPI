package helps

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type gzipRoundTripFunc func(*http.Request) (*http.Response, error)

func (f gzipRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type gzipSeenRequest struct {
	encoding      string
	contentLength int64
	header        http.Header
	wire          []byte
}

func gzipTestResponse(status int) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("body"))}
}

// newGzipTestClient answers the nth request with statuses[n] (200 once exhausted) and records what it received.
func newGzipTestClient(t *testing.T, statuses ...int) (*http.Client, *[]gzipSeenRequest) {
	t.Helper()
	var seen []gzipSeenRequest
	client := &http.Client{Transport: gzipRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		wire, errRead := io.ReadAll(req.Body)
		if errRead != nil {
			t.Errorf("read request body error: %v", errRead)
		}
		seen = append(seen, gzipSeenRequest{
			encoding:      req.Header.Get("Content-Encoding"),
			contentLength: req.ContentLength,
			header:        req.Header.Clone(),
			wire:          wire,
		})
		status := http.StatusOK
		if len(seen) <= len(statuses) {
			status = statuses[len(seen)-1]
		}
		return gzipTestResponse(status), nil
	})}
	return client, &seen
}

func newGzipTestRequest(t *testing.T, plain []byte) *http.Request {
	t.Helper()
	req, errNew := http.NewRequest(http.MethodPost, "https://upstream.example/v1", bytes.NewReader(plain))
	if errNew != nil {
		t.Fatalf("new request error: %v", errNew)
	}
	req.Header.Set("Authorization", "Bearer token")
	return req
}

func gunzipForTest(t *testing.T, compressed []byte) []byte {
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

func TestGzipRequestBodyRoundTrips(t *testing.T) {
	plain := []byte(strings.Repeat("compressible payload ", 256))

	compressed, ok := GzipRequestBody(plain, gzip.BestSpeed)
	if !ok || len(compressed) >= len(plain) {
		t.Fatalf("GzipRequestBody() = (%d bytes, %t), want a smaller body", len(compressed), ok)
	}
	if !bytes.Equal(gunzipForTest(t, compressed), plain) {
		t.Fatal("decompressed payload differs from the original")
	}
}

func TestGzipRequestBodyAppliesLevel(t *testing.T) {
	plain := []byte(strings.Repeat("compressible payload ", 256))

	for _, tt := range []struct {
		level      int
		wantHeader byte
	}{
		{level: gzip.BestSpeed, wantHeader: 4},
		{level: gzip.BestCompression, wantHeader: 2},
	} {
		compressed, ok := GzipRequestBody(plain, tt.level)
		if !ok {
			t.Fatalf("GzipRequestBody(level %d) did not compress", tt.level)
		}
		// NOTE: The gzip header's XFL byte records BestCompression as 2 and BestSpeed as 4.
		if compressed[8] != tt.wantHeader {
			t.Fatalf("level %d: XFL = %d, want %d", tt.level, compressed[8], tt.wantHeader)
		}
	}
}

func TestGzipRequestBodyKeepsPayloadWhenNotSmaller(t *testing.T) {
	if compressed, ok := GzipRequestBody([]byte(`{}`), gzip.BestSpeed); ok || compressed != nil {
		t.Fatalf("GzipRequestBody(tiny) = (%d bytes, %t), want (nil, false)", len(compressed), ok)
	}
}

func TestDoWithGzipFallbackSendsGzipCopy(t *testing.T) {
	plain := []byte(strings.Repeat("compressible payload ", 256))
	client, seen := newGzipTestClient(t)

	resp, errDo := DoWithGzipFallback(client, newGzipTestRequest(t, plain), 1024, gzip.BestSpeed, func(*http.Response) bool { return false })
	if errDo != nil {
		t.Fatalf("DoWithGzipFallback error: %v", errDo)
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
	if !bytes.Equal(gunzipForTest(t, got.wire), plain) {
		t.Fatal("decompressed body differs from the plain payload")
	}
	if got.header.Get("Authorization") != "Bearer token" {
		t.Fatalf("Authorization = %q, want preserved", got.header.Get("Authorization"))
	}
}

func TestDoWithGzipFallbackLeavesBodyPlain(t *testing.T) {
	big := []byte(strings.Repeat("compressible payload ", 256))
	tests := []struct {
		name string
		req  func(t *testing.T) *http.Request
		min  int
	}{
		{name: "below threshold", req: func(t *testing.T) *http.Request { return newGzipTestRequest(t, big) }, min: len(big) + 1},
		{name: "not smaller", req: func(t *testing.T) *http.Request { return newGzipTestRequest(t, []byte(`{}`)) }, min: 1},
		{name: "no replayable body", req: func(t *testing.T) *http.Request {
			req := newGzipTestRequest(t, big)
			req.GetBody = nil
			return req
		}, min: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, seen := newGzipTestClient(t)
			req := tt.req(t)
			plainLength := req.ContentLength

			resp, errDo := DoWithGzipFallback(client, req, tt.min, gzip.BestSpeed, func(*http.Response) bool { return true })
			if errDo != nil {
				t.Fatalf("DoWithGzipFallback error: %v", errDo)
			}
			defer func() { _ = resp.Body.Close() }()

			if len(*seen) != 1 || (*seen)[0].encoding != "" || int64(len((*seen)[0].wire)) != plainLength {
				t.Fatalf("seen = %+v, want one plain request of %d bytes", *seen, plainLength)
			}
		})
	}
}

func TestDoWithGzipFallbackResendsPlainWhenRefused(t *testing.T) {
	plain := []byte(strings.Repeat("compressible payload ", 256))
	client, seen := newGzipTestClient(t, http.StatusUnsupportedMediaType)

	resp, errDo := DoWithGzipFallback(client, newGzipTestRequest(t, plain), 1024, gzip.BestSpeed, func(resp *http.Response) bool {
		return resp.StatusCode == http.StatusUnsupportedMediaType
	})
	if errDo != nil {
		t.Fatalf("DoWithGzipFallback error: %v", errDo)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want the plain resend's 200", resp.StatusCode)
	}
	if len(*seen) != 2 || (*seen)[0].encoding != "gzip" || (*seen)[1].encoding != "" {
		t.Fatalf("seen = %+v, want a gzip attempt then a plain one", *seen)
	}
	if !bytes.Equal((*seen)[1].wire, plain) || (*seen)[1].contentLength != int64(len(plain)) {
		t.Fatal("plain resend differs from the original payload")
	}
	if (*seen)[1].header.Get("Authorization") != "Bearer token" {
		t.Fatal("plain resend lost its headers")
	}
}

func TestDoWithGzipFallbackKeepsAcceptedResponse(t *testing.T) {
	plain := []byte(strings.Repeat("compressible payload ", 256))
	client, seen := newGzipTestClient(t, http.StatusInternalServerError)

	resp, errDo := DoWithGzipFallback(client, newGzipTestRequest(t, plain), 1024, gzip.BestSpeed, func(*http.Response) bool { return false })
	if errDo != nil {
		t.Fatalf("DoWithGzipFallback error: %v", errDo)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusInternalServerError || len(*seen) != 1 {
		t.Fatalf("status = %d after %d attempts, want 500 after 1", resp.StatusCode, len(*seen))
	}
}

func TestDoWithGzipFallbackDoesNotResendOnTransportError(t *testing.T) {
	plain := []byte(strings.Repeat("compressible payload ", 256))
	attempts := 0
	client := &http.Client{Transport: gzipRoundTripFunc(func(*http.Request) (*http.Response, error) {
		attempts++
		return nil, errors.New("dial failed")
	})}

	if _, errDo := DoWithGzipFallback(client, newGzipTestRequest(t, plain), 1024, gzip.BestSpeed, func(*http.Response) bool { return true }); errDo == nil {
		t.Fatal("DoWithGzipFallback error = nil, want the transport error")
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}
