package auth

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const defaultOAuthProbeTimeout = 5 * time.Second

// ProbeOAuthEndpoint sends a lightweight HEAD request to targetURL before OAuth
// token renewal. Network/transport errors and proxy gateway errors defer
// renewal via ErrRefreshDeferred so single-use refresh tokens are not spent or
// marked failed while connectivity is unavailable.
func ProbeOAuthEndpoint(ctx context.Context, client *http.Client, targetURL, label string) error {
	targetURL = strings.TrimSpace(targetURL)
	if targetURL == "" {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if errCtx := ctx.Err(); errCtx != nil {
		return errCtx
	}
	if strings.TrimSpace(label) == "" {
		label = "OAuth"
	}
	if client == nil {
		client = &http.Client{Timeout: defaultOAuthProbeTimeout}
	}

	probeCtx, cancelProbe := context.WithTimeout(ctx, defaultOAuthProbeTimeout)
	defer cancelProbe()

	req, errReq := http.NewRequestWithContext(probeCtx, http.MethodHead, targetURL, nil)
	if errReq != nil {
		return fmt.Errorf("%s renewal deferred: invalid probe request: %w: %w", label, errReq, ErrRefreshDeferred)
	}

	resp, errDo := client.Do(req)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if errDo != nil {
		if errCtx := ctx.Err(); errCtx != nil {
			return errCtx
		}
		return fmt.Errorf("%s renewal deferred: network probe failed: %w: %w", label, errDo, ErrRefreshDeferred)
	}
	if resp != nil && (resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusGatewayTimeout) {
		return fmt.Errorf("%s renewal deferred: network probe received HTTP %d: %w", label, resp.StatusCode, ErrRefreshDeferred)
	}
	return nil
}
