package auth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type probeRoundTripFunc func(*http.Request) (*http.Response, error)

func (f probeRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestProbeOAuthEndpoint_SendsHEADAndAllowsReachableResponses(t *testing.T) {
	statuses := []int{
		http.StatusOK,
		http.StatusNoContent,
		http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusMethodNotAllowed,
	}
	for _, status := range statuses {
		var gotMethod string
		client := &http.Client{
			Transport: probeRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				gotMethod = req.Method
				return &http.Response{
					StatusCode: status,
					Body:       io.NopCloser(strings.NewReader("")),
					Header:     make(http.Header),
					Request:    req,
				}, nil
			}),
		}
		if err := ProbeOAuthEndpoint(context.Background(), client, "https://oauth.example.test/token", "Test"); err != nil {
			t.Fatalf("status %d: ProbeOAuthEndpoint() = %v, want nil", status, err)
		}
		if gotMethod != http.MethodHead {
			t.Fatalf("status %d: method = %q, want %q", status, gotMethod, http.MethodHead)
		}
	}
}

func TestProbeOAuthEndpoint_DefersOnNetworkAndGatewayErrors(t *testing.T) {
	t.Run("transport_error", func(t *testing.T) {
		client := &http.Client{
			Transport: probeRoundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("dial tcp: lookup oauth.example.test: no such host")
			}),
		}
		err := ProbeOAuthEndpoint(context.Background(), client, "https://oauth.example.test/token", "Claude")
		if !errors.Is(err, ErrRefreshDeferred) {
			t.Fatalf("ProbeOAuthEndpoint() = %v, want ErrRefreshDeferred", err)
		}
	})

	for _, status := range []int{http.StatusBadGateway, http.StatusGatewayTimeout} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			client := &http.Client{
				Transport: probeRoundTripFunc(func(req *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: status,
						Body:       io.NopCloser(strings.NewReader("")),
						Header:     make(http.Header),
						Request:    req,
					}, nil
				}),
			}
			err := ProbeOAuthEndpoint(context.Background(), client, "https://oauth.example.test/token", "Codex")
			if !errors.Is(err, ErrRefreshDeferred) {
				t.Fatalf("status %d: ProbeOAuthEndpoint() = %v, want ErrRefreshDeferred", status, err)
			}
		})
	}
}

func TestProbeOAuthEndpoint_PreservesCallerCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client := &http.Client{
		Transport: probeRoundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Fatal("transport should not be invoked when caller ctx is already canceled")
			return nil, nil
		}),
	}
	err := ProbeOAuthEndpoint(ctx, client, "https://oauth.example.test/token", "Test")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ProbeOAuthEndpoint() = %v, want context.Canceled", err)
	}
	if errors.Is(err, ErrRefreshDeferred) {
		t.Fatalf("ProbeOAuthEndpoint() = %v, must not mask caller cancellation as ErrRefreshDeferred", err)
	}
}
