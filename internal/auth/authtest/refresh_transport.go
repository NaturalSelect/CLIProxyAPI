package authtest

import "net/http"

type RefreshTransport func(*http.Request) (*http.Response, error)

func (f RefreshTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// NOTE: The connectivity probe is not a token exchange and must not count as a refresh.
	if req.Method == http.MethodHead {
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: req}, nil
	}
	return f(req)
}
