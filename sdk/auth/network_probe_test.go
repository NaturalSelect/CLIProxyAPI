package auth

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	baseauth "github.com/router-for-me/CLIProxyAPI/v8/internal/auth"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/googleultra"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/config"
)

type probeTestRoundTripper func(*http.Request) (*http.Response, error)

func (fn probeTestRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func newFailingProbeClient(t *testing.T, postCalls *atomic.Int32, headErr error, headStatus int) *http.Client {
	t.Helper()
	return &http.Client{
		Transport: probeTestRoundTripper(func(req *http.Request) (*http.Response, error) {
			if req.Method == http.MethodHead {
				if headErr != nil {
					return nil, headErr
				}
				return &http.Response{
					StatusCode: headStatus,
					Body:       http.NoBody,
					Request:    req,
				}, nil
			}
			postCalls.Add(1)
			t.Errorf("unexpected %s %s after failed HEAD probe", req.Method, req.URL.String())
			return nil, errors.New("unexpected non-HEAD request")
		}),
	}
}

func TestOAuthRenewalsDeferWithoutPOSTOnProbeFailure(t *testing.T) {
	cfg := &config.Config{}
	_, guJWK, errKey := googleultra.GenerateDPoPKey()
	if errKey != nil {
		t.Fatalf("GenerateDPoPKey: %v", errKey)
	}
	guCfg := &config.Config{
		GoogleUltra: config.GoogleUltraConfig{
			ClientID:      "test-client-id",
			ClientSecret:  "test-client-secret",
			ClientVersion: "1.0.0",
		},
	}
	netErr := errors.New("dial tcp: network is unreachable")

	cases := []struct {
		name string
		run  func(ctx context.Context, client *http.Client) error
		want error
	}{
		{
			name: "claude",
			want: baseauth.ErrRefreshDeferred,
			run: func(ctx context.Context, client *http.Client) error {
				auth := &cliproxyauth.Auth{ID: "claude-probe", Provider: "claude", Metadata: map[string]any{"refresh_token": "rt"}}
				_, err := RefreshClaude(ctx, cfg, auth, client, nil)
				return err
			},
		},
		{
			name: "codex_outer",
			want: baseauth.ErrRefreshDeferred,
			run: func(ctx context.Context, client *http.Client) error {
				auth := &cliproxyauth.Auth{ID: "codex-probe", Provider: "codex", Metadata: map[string]any{"refresh_token": "rt"}}
				_, err := RefreshCodexOuter(ctx, NewCodexGrantClient(cfg, "", client), auth, "rt")
				return err
			},
		},
		{
			name: "codex_siwc",
			want: baseauth.ErrRefreshDeferred,
			run: func(ctx context.Context, client *http.Client) error {
				fields := map[string]any{"refresh_token": "rt", "client_id": "cid", "device_id": "did"}
				_, err := RefreshCodexSIWC(ctx, NewCodexGrantClient(cfg, "", client), fields)
				return err
			},
		},
		{
			name: "antigravity",
			want: baseauth.ErrRefreshDeferred,
			run: func(ctx context.Context, client *http.Client) error {
				_, err := ExchangeAntigravityGrant(ctx, client, "rt", time.Now)
				return err
			},
		},
		{
			name: "google_ultra",
			want: baseauth.ErrRefreshDeferred,
			run: func(ctx context.Context, client *http.Client) error {
				auth := &cliproxyauth.Auth{
					ID:       "gu-probe",
					Provider: "google-ultra",
					Metadata: map[string]any{"refresh_token": "rt"},
					Storage:  &googleultra.GoogleUltraTokenStorage{DPoP: &googleultra.DPoPConfig{JWK: guJWK}},
				}
				_, err := RefreshGoogleUltra(ctx, guCfg, auth, client, "")
				return err
			},
		},
		{
			name: "xai",
			want: baseauth.ErrRefreshDeferred,
			run: func(ctx context.Context, client *http.Client) error {
				auth := &cliproxyauth.Auth{ID: "xai-probe", Provider: "xai", Metadata: map[string]any{"refresh_token": "rt", "token_endpoint": "https://auth.x.ai/oauth2/token"}}
				_, err := RefreshXAI(ctx, cfg, auth, client)
				return err
			},
		},
		{
			name: "kimi",
			want: baseauth.ErrRefreshDeferred,
			run: func(ctx context.Context, client *http.Client) error {
				auth := &cliproxyauth.Auth{ID: "kimi-probe", Provider: "kimi", Metadata: map[string]any{"refresh_token": "rt"}}
				_, err := RefreshKimi(ctx, cfg, auth, client)
				return err
			},
		},
		{
			name: "copilot",
			want: baseauth.ErrRefreshDeferred,
			run: func(ctx context.Context, client *http.Client) error {
				auth := &cliproxyauth.Auth{ID: "copilot-probe", Provider: "copilot", Metadata: map[string]any{"refresh_token": "gho_rt"}}
				_, err := RefreshCopilot(ctx, client, auth, "gho_rt")
				return err
			},
		},
		{
			name: "meta",
			want: baseauth.ErrRefreshDeferred,
			run: func(ctx context.Context, client *http.Client) error {
				auth := &cliproxyauth.Auth{ID: "meta-probe", Provider: "meta", Metadata: map[string]any{"dca_token": "dca:rt"}}
				_, err := RefreshMeta(ctx, cfg, auth, "dca:rt", client)
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/network_error", func(t *testing.T) {
			var postCalls atomic.Int32
			client := newFailingProbeClient(t, &postCalls, netErr, 0)
			err := tc.run(context.Background(), client)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want errors.Is(_, %v)", err, tc.want)
			}
			if postCalls.Load() != 0 {
				t.Fatalf("POST calls = %d, want 0", postCalls.Load())
			}
		})
		t.Run(tc.name+"/bad_gateway_502", func(t *testing.T) {
			var postCalls atomic.Int32
			client := newFailingProbeClient(t, &postCalls, nil, http.StatusBadGateway)
			err := tc.run(context.Background(), client)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want errors.Is(_, %v)", err, tc.want)
			}
			if postCalls.Load() != 0 {
				t.Fatalf("POST calls = %d, want 0", postCalls.Load())
			}
		})
	}
}

type probeDeferExecutor struct {
	client *http.Client
}

func (e *probeDeferExecutor) Identifier() string { return "antigravity" }
func (e *probeDeferExecutor) Execute(context.Context, *cliproxyauth.Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
	return cliproxyexecutor.Response{}, nil
}
func (e *probeDeferExecutor) ExecuteStream(context.Context, *cliproxyauth.Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (*cliproxyexecutor.StreamResult, error) {
	return nil, nil
}
func (e *probeDeferExecutor) Refresh(ctx context.Context, auth *cliproxyauth.Auth) (*cliproxyauth.Auth, error) {
	_, err := ExchangeAntigravityGrant(ctx, e.client, "rt-mgr", time.Now)
	return nil, err
}
func (e *probeDeferExecutor) CountTokens(context.Context, *cliproxyauth.Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
	return cliproxyexecutor.Response{}, nil
}
func (e *probeDeferExecutor) HttpRequest(context.Context, *cliproxyauth.Auth, *http.Request) (*http.Response, error) {
	return nil, nil
}

func TestManagerForceRefreshDefersCleanlyWhenProbeFails(t *testing.T) {
	var postCalls atomic.Int32
	client := newFailingProbeClient(t, &postCalls, errors.New("connection timed out"), 0)

	manager := cliproxyauth.NewManager(nil, nil, nil)
	manager.RegisterExecutor(&probeDeferExecutor{client: client})

	auth := &cliproxyauth.Auth{
		ID:       "ag-probe-defer",
		Provider: "antigravity",
		Status:   cliproxyauth.StatusActive,
		Metadata: map[string]any{
			"refresh_token": "rt-mgr",
			"expired":       time.Now().Add(-time.Minute).UTC().Format(time.RFC3339),
		},
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("Register error = %v", err)
	}

	_, errRefresh := manager.ForceRefreshAuth(context.Background(), auth.ID)
	if !errors.Is(errRefresh, baseauth.ErrRefreshDeferred) {
		t.Fatalf("ForceRefreshAuth err = %v, want ErrRefreshDeferred", errRefresh)
	}
	if postCalls.Load() != 0 {
		t.Fatalf("POST calls = %d, want 0", postCalls.Load())
	}

	snap, ok := manager.GetByID(auth.ID)
	if !ok || snap == nil {
		t.Fatalf("GetByID(%s) missing", auth.ID)
	}
	if snap.RefreshFailures != 0 || snap.Unavailable || snap.Status != cliproxyauth.StatusActive {
		t.Fatalf("credential marked failed on probe deferral: failures=%d unavailable=%v status=%v", snap.RefreshFailures, snap.Unavailable, snap.Status)
	}
	if snap.NextRefreshAfter.IsZero() {
		t.Fatal("NextRefreshAfter is zero, want scheduled retry")
	}
}
