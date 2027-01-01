package management

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MoeForge/moego/json"
	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/copilot"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestListAuthFileUsage_CopilotReturnsEntries(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	manager := coreauth.NewManager(nil, &coreauth.BalancedHashSelector{}, nil)
	auth := &coreauth.Auth{ID: "auth-copilot-1", Provider: copilot.Provider, FileName: "copilot-1.json"}
	auth.RateLimits = map[string]any{
		copilot.PremiumInteractions: copilot.MonthlyQuota{Percent: 27, ResetAt: "2027-01-01T00:00:00Z"},
		"completions":               copilot.MonthlyQuota{Percent: 0, ResetAt: "2027-01-01T00:00:00Z"},
		"observed_at":               "2026-12-23T06:00:00Z",
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	usage := listAuthFileUsage(t, manager)
	if len(usage) != 2 {
		t.Fatalf("len(usage) = %d, want 2: %+v", len(usage), usage)
	}

	main := usage[0]
	if main["id"] != auth.ID || main["name"] != "copilot-1.json" || main["type"] != "copilot" || main["group"] != "premium_interactions" {
		t.Fatalf("main entry = %+v", main)
	}
	assertUsageWindowPercent(t, main, "usage_monthly", 27)
	assertUsageWindowPercent(t, main, "usage_7d", -1)
	assertUsageWindowPercent(t, main, "usage_5h", -1)
	if main["usage_monthly"].(map[string]any)["reset_at"] != "2027-01-01T00:00:00Z" || main["observed_at"] != "2026-12-23T06:00:00Z" {
		t.Fatalf("main timestamps = %+v", main)
	}

	completions := usage[1]
	if completions["id"] != auth.ID || completions["name"] != "copilot-1.json (completions)" || completions["type"] != "copilot-completions" || completions["group"] != "completions" {
		t.Fatalf("completions entry = %+v", completions)
	}
	assertUsageWindowPercent(t, completions, "usage_monthly", 0)
}

func TestListAuthFileUsage_ClaudeReturnsOneEntry(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	manager := coreauth.NewManager(nil, &coreauth.BalancedHashSelector{}, nil)
	auth := &coreauth.Auth{ID: "auth-claude-1", Provider: "claude", FileName: "claude-1.json"}
	auth.RateLimits = map[string]any{
		"7d_utilization": 12,
		"7d_reset":       "2026-08-17T05:29:20Z",
		"5h_utilization": 40,
		"5h_reset":       "2026-08-10T20:22:39Z",
		"observed_at":    "2026-08-10T18:00:00Z",
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	usage := listAuthFileUsage(t, manager)
	if len(usage) != 1 {
		t.Fatalf("len(usage) = %d, want 1: %+v", len(usage), usage)
	}
	entry := usage[0]
	if entry["name"] != "claude-1.json" {
		t.Fatalf("name = %v, want claude-1.json", entry["name"])
	}
	if entry["type"] != "claude" {
		t.Fatalf("type = %v, want claude", entry["type"])
	}
	if _, hasGroup := entry["group"]; hasGroup {
		t.Fatalf("claude entry should not have a group field: %+v", entry)
	}
}

func TestListAuthFileUsage_AntigravityReturnsTwoEntries(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	manager := coreauth.NewManager(nil, &coreauth.BalancedHashSelector{}, nil)
	auth := &coreauth.Auth{ID: "auth-antigravity-1", Provider: "antigravity", FileName: "antigravity-1.json"}
	geminiUtil, thirdPartyUtil := 3, 100
	groups := []coreauth.AntigravityQuotaGroup{
		{
			GroupID:     "gemini",
			DisplayName: "Gemini Models",
			Long:        &coreauth.AntigravityQuotaWindow{Utilization: &geminiUtil, Reset: "2026-08-17T05:29:20Z"},
		},
		{
			GroupID:     "3p",
			DisplayName: "Third-Party Models",
			Long:        &coreauth.AntigravityQuotaWindow{Utilization: &thirdPartyUtil, Reset: "2026-08-15T13:17:37Z"},
		},
	}
	if !coreauth.SetAntigravityQuotaGroups(auth, groups, time.Now()) {
		t.Fatalf("SetAntigravityQuotaGroups = false, want true")
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	usage := listAuthFileUsage(t, manager)
	if len(usage) != 2 {
		t.Fatalf("len(usage) = %d, want 2: %+v", len(usage), usage)
	}

	byName := make(map[string]map[string]any)
	for _, entry := range usage {
		name, _ := entry["name"].(string)
		byName[name] = entry
	}

	gemini, ok := byName["antigravity-1.json (gemini)"]
	if !ok {
		t.Fatalf("missing gemini entry, got names: %+v", byName)
	}
	if gemini["id"] != "auth-antigravity-1" || gemini["type"] != "antigravity-gemini" || gemini["group"] != "gemini" {
		t.Fatalf("gemini entry = %+v", gemini)
	}
	window7d, ok := gemini["usage_7d"].(map[string]any)
	if !ok || int(window7d["percent"].(float64)) != 3 {
		t.Fatalf("gemini usage_7d = %+v", gemini["usage_7d"])
	}

	thirdParty, ok := byName["antigravity-1.json (3p)"]
	if !ok {
		t.Fatalf("missing 3p entry, got names: %+v", byName)
	}
	if thirdParty["id"] != "auth-antigravity-1" || thirdParty["type"] != "antigravity-3p" || thirdParty["group"] != "3p" {
		t.Fatalf("3p entry = %+v", thirdParty)
	}
}

func TestListAuthFileUsage_ClaudeFableWindowReturnsSeparateEntry(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	manager := coreauth.NewManager(nil, &coreauth.BalancedHashSelector{}, nil)
	auth := &coreauth.Auth{ID: "auth-claude-2", Provider: "claude", FileName: "claude-2.json"}
	auth.RateLimits = map[string]any{
		"7d_utilization":    12,
		"7d_reset":          "2026-08-17T05:29:20Z",
		"5h_utilization":    40,
		"5h_reset":          "2026-08-10T20:22:39Z",
		"7d_oi_utilization": 9,
		"7d_oi_reset":       "2026-08-31T00:00:00Z",
		"7d_oi_status":      "allowed",
		"observed_at":       "2026-08-10T18:00:00Z",
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	usage := listAuthFileUsage(t, manager)
	if len(usage) != 2 {
		t.Fatalf("len(usage) = %d, want 2: %+v", len(usage), usage)
	}

	byName := make(map[string]map[string]any)
	for _, entry := range usage {
		entryName, _ := entry["name"].(string)
		byName[entryName] = entry
	}

	main, ok := byName["claude-2.json"]
	if !ok {
		t.Fatalf("missing main entry, got names: %+v", byName)
	}
	if main["type"] != "claude" {
		t.Fatalf("main type = %v, want claude", main["type"])
	}
	mainWindow7d, ok := main["usage_7d"].(map[string]any)
	if !ok || int(mainWindow7d["percent"].(float64)) != 12 {
		t.Fatalf("main usage_7d = %+v", main["usage_7d"])
	}

	fable, ok := byName["claude-2.json (claude-fable)"]
	if !ok {
		t.Fatalf("missing claude-fable entry, got names: %+v", byName)
	}
	if fable["id"] != "auth-claude-2" || fable["type"] != "claude-fable" || fable["group"] != "claude-fable" {
		t.Fatalf("fable entry = %+v", fable)
	}
	fableWindow7d, ok := fable["usage_7d"].(map[string]any)
	if !ok || int(fableWindow7d["percent"].(float64)) != 9 || fableWindow7d["reset_at"] != "2026-08-31T00:00:00Z" {
		t.Fatalf("fable usage_7d = %+v", fable["usage_7d"])
	}
	if _, has5h := fable["usage_5h"]; has5h {
		t.Fatalf("fable entry should not have usage_5h: %+v", fable)
	}
	if fable["observed_at"] != "2026-08-10T18:00:00Z" {
		t.Fatalf("fable observed_at = %v", fable["observed_at"])
	}
}

func TestListAuthFileUsage_CodexMapsSecondaryToWeeklyAndPrimaryToFiveHour(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	manager := coreauth.NewManager(nil, &coreauth.BalancedHashSelector{}, nil)
	auth := &coreauth.Auth{ID: "auth-codex-1", Provider: "codex", FileName: "codex-1.json"}
	auth.RateLimits = map[string]any{
		"primary_used_percent":   0,
		"primary_reset_at":       "2026-10-05T22:20:31Z",
		"secondary_used_percent": 5,
		"secondary_reset_at":     "2026-10-10T08:23:29Z",
		"observed_at":            "2026-10-05T17:20:31Z",
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	usage := listAuthFileUsage(t, manager)
	if len(usage) != 1 {
		t.Fatalf("len(usage) = %d, want 1: %+v", len(usage), usage)
	}
	entry := usage[0]
	window7d, ok := entry["usage_7d"].(map[string]any)
	if !ok || int(window7d["percent"].(float64)) != 5 || window7d["reset_at"] != "2026-10-10T08:23:29Z" {
		t.Fatalf("usage_7d = %+v, want the secondary window", entry["usage_7d"])
	}
	window5h, ok := entry["usage_5h"].(map[string]any)
	if !ok || int(window5h["percent"].(float64)) != 0 || window5h["reset_at"] != "2026-10-05T22:20:31Z" {
		t.Fatalf("usage_5h = %+v, want the primary window", entry["usage_5h"])
	}
}

func TestListAuthFileUsage_CodexClassifiesWindowsByDuration(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	testCases := []struct {
		name       string
		rateLimits map[string]any
		want7d     int
		want5h     int
	}{
		{
			name: "weekly-only account reports the weekly window as primary",
			rateLimits: map[string]any{
				"primary_used_percent":   37,
				"primary_window_minutes": 10080,
				"primary_reset_at":       "2026-10-10T08:23:29Z",
			},
			want7d: 37,
			want5h: -1,
		},
		{
			name: "short and weekly windows keep their own slots",
			rateLimits: map[string]any{
				"primary_used_percent":     3,
				"primary_window_minutes":   300,
				"primary_reset_at":         "2026-10-05T22:20:31Z",
				"secondary_used_percent":   41,
				"secondary_window_minutes": 10080,
				"secondary_reset_at":       "2026-10-10T08:23:29Z",
			},
			want7d: 41,
			want5h: 3,
		},
		{
			name: "primary without duration stays the short window",
			rateLimits: map[string]any{
				"primary_used_percent": 8,
				"primary_reset_at":     "2026-10-05T22:20:31Z",
			},
			want7d: -1,
			want5h: 8,
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			manager := coreauth.NewManager(nil, &coreauth.BalancedHashSelector{}, nil)
			auth := &coreauth.Auth{ID: "auth-codex-1", Provider: "codex", FileName: "codex-1.json", RateLimits: testCase.rateLimits}
			if _, err := manager.Register(context.Background(), auth); err != nil {
				t.Fatalf("register auth: %v", err)
			}

			usage := listAuthFileUsage(t, manager)
			if len(usage) != 1 {
				t.Fatalf("len(usage) = %d, want 1: %+v", len(usage), usage)
			}
			assertUsageWindowPercent(t, usage[0], "usage_7d", testCase.want7d)
			assertUsageWindowPercent(t, usage[0], "usage_5h", testCase.want5h)
		})
	}
}

// assertUsageWindowPercent checks entry[key].percent equals want, or that the
// window is absent when want is -1.
func assertUsageWindowPercent(t *testing.T, entry map[string]any, key string, want int) {
	t.Helper()
	window, present := entry[key].(map[string]any)
	if want == -1 {
		if present {
			t.Fatalf("%s = %+v, want it absent", key, entry[key])
		}
		return
	}
	if !present || int(window["percent"].(float64)) != want {
		t.Fatalf("%s = %+v, want percent %d", key, entry[key], want)
	}
}

// listAuthFileUsage calls ListAuthFileUsage through the HTTP handler and
// decodes the "usage" array, exercising sorting and JSON encoding along with
// buildAuthUsageEntries.
func listAuthFileUsage(t *testing.T, manager *coreauth.Manager) []map[string]any {
	t.Helper()
	h := &Handler{authManager: manager}
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v8/management/credentials/usage", nil)
	h.ListAuthFileUsage(ctx)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Usage []map[string]any `json:"usage"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return payload.Usage
}
