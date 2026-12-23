package executor

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/copilot"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestCopilotUsageRefresh(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	manager.RegisterExecutor(NewCopilotExecutor(&config.Config{}))
	auth := copilotTestAuth(t, "copilot-1", "claude-opus-5", copilot.Chat)
	auth.Status = coreauth.StatusActive
	auth.Metadata["refresh_token"] = "github-grant"
	if _, err := manager.Register(t.Context(), auth); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		ctx := context.WithValue(t.Context(), "cliproxy.roundtripper", roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodGet || req.URL.String() != "https://api.github.com/copilot_internal/user" {
				t.Errorf("unexpected probe: %s %s", req.Method, req.URL)
			}
			if req.Header.Get("Authorization") != "Bearer github-grant" || req.Header.Get("Accept") != "application/json" || req.UserAgent() != copilot.CLIUserAgent {
				t.Error("expected GitHub grant and Copilot JSON headers")
			}
			if calls.Add(1) > 1 {
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
			}
			body := `{"quota_reset_date_utc":"2027-01-01T00:00:00Z","quota_snapshots":{
				"premium_interactions":{"percent_remaining":73.4,"entitlement":300,"remaining":200},
				"chat":{"unlimited":true,"percent_remaining":0},
				"completions":{"entitlement":2000,"remaining":2000}}}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		}))
		manager.StartUsageRefresh(ctx, time.Minute)
		defer manager.StopUsageRefresh()
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if got := calls.Load(); got != 1 {
			t.Fatalf("calls while snapshot is fresh = %d, want 1", got)
		}
		first, _ := manager.GetByID(auth.ID)
		const resetAt = "2027-01-01T00:00:00Z"
		if got := first.RateLimits[copilot.PremiumInteractions]; got != (copilot.MonthlyQuota{Percent: 27, ResetAt: resetAt}) {
			t.Fatalf("premium quota = %+v", got)
		}
		if got := first.RateLimits["completions"]; got != (copilot.MonthlyQuota{Percent: 0, ResetAt: resetAt}) {
			t.Fatalf("completions quota = %+v", got)
		}
		if _, ok := first.RateLimits["chat"]; ok || first.RateLimits["observed_at"] == nil {
			t.Fatalf("unexpected snapshot: %+v", first.RateLimits)
		}
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		current, _ := manager.GetByID(auth.ID)
		if got := calls.Load(); got != 2 || !maps.Equal(current.RateLimits, first.RateLimits) {
			t.Fatalf("expected failed probe to preserve quota: calls=%d, snapshot=%+v", got, current.RateLimits)
		}
		if current.Status != coreauth.StatusActive || current.Success != 0 || current.Failed != 0 {
			t.Fatalf("usage probe affected auth: status=%v success=%d failed=%d", current.Status, current.Success, current.Failed)
		}
	})
}

func TestCopilotRefreshOnlyExchangesCredentials(t *testing.T) {
	for _, base := range []string{"https://api.individual.githubcopilot.com", "https://api.business.githubcopilot.com"} {
		t.Run(base, func(t *testing.T) {
			auth := copilotTestAuth(t, "a", "claude-opus-5", copilot.Chat)
			auth.Metadata["refresh_token"] = "github-grant"
			previous := auth.CopilotCatalog
			calls := 0
			ctx := context.WithValue(context.Background(), "cliproxy.roundtripper", roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodHead && r.URL.Path == "/copilot_internal/v2/token" && r.URL.Host == "api.github.com" {
					return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody, Request: r}, nil
				}
				calls++
				if r.URL.Path != "/copilot_internal/v2/token" || r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != "Bearer github-grant" {
					t.Fatalf("credential refresh must not fetch the directory: %s", r.URL.Path)
				}
				payload := fmt.Sprintf(`{"token":"replacement","expires_at":%d,"endpoints":{"api":%q}}`, time.Now().Add(time.Hour).Unix(), base)
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(payload)), Request: r}, nil
			}))
			updated, err := NewCopilotExecutor(&config.Config{}).Refresh(ctx, auth)
			if err != nil || calls != 1 || updated.Metadata["access_token"] != "replacement" {
				t.Fatalf("refresh did not return the new token: %v (calls=%d)", err, calls)
			}
			if base == auth.Metadata["base_url"] {
				if updated.CopilotCatalog != previous {
					t.Fatal("same-origin refresh discarded the cached catalog")
				}
			} else if updated.CopilotCatalog != copilot.UnavailableCatalog {
				t.Fatal("changed origin retained the old entitlement")
			}
			if auth.CopilotCatalog != previous || auth.Metadata["access_token"] == "replacement" {
				t.Fatal("refresh mutated its input")
			}
		})
	}
}
