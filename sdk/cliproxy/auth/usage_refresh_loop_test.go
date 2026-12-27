package auth

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

func TestBuildUsageProbeRequestSelectsOnlySafeProviderModel(t *testing.T) {
	testCases := []struct {
		name          string
		provider      string
		modelIDs      []string
		expectedModel string
		expectedOK    bool
	}{
		{
			name:          "claude selects haiku after other models",
			provider:      "claude",
			modelIDs:      []string{"deepseek-v4-flash", "claude-haiku-4-5"},
			expectedModel: "claude-haiku-4-5",
			expectedOK:    true,
		},
		{
			name:       "claude rejects models without haiku",
			provider:   "claude",
			modelIDs:   []string{"deepseek-v4-flash", "MiniMax-M3"},
			expectedOK: false,
		},
		{
			name:       "codex has no model probe because it uses wham usage",
			provider:   "codex",
			modelIDs:   []string{"gpt-5.6-sol", "gpt-5.6-luna"},
			expectedOK: false,
		},
	}

	modelRegistry := registry.GetGlobalRegistry()
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			clientID := "usage-refresh-test-" + strings.ReplaceAll(testCase.name, " ", "-")
			models := make([]*registry.ModelInfo, 0, len(testCase.modelIDs))
			for _, modelID := range testCase.modelIDs {
				models = append(models, &registry.ModelInfo{ID: modelID})
			}

			modelRegistry.RegisterClient(clientID, testCase.provider, models)
			t.Cleanup(func() {
				modelRegistry.UnregisterClient(clientID)
			})

			request, _, ok := buildUsageProbeRequest(&Auth{
				ID:       clientID,
				Provider: testCase.provider,
			})
			if ok != testCase.expectedOK {
				t.Fatalf("buildUsageProbeRequest() ok = %t, want %t", ok, testCase.expectedOK)
			}
			if request.Model != testCase.expectedModel {
				t.Fatalf("buildUsageProbeRequest() model = %q, want %q", request.Model, testCase.expectedModel)
			}
		})
	}
}

type usageProbePrepareExecutor struct {
	prepareCalls atomic.Int32
	executeCalls atomic.Int32
	inFlight     atomic.Int32
	maxInFlight  atomic.Int32
}

func (e *usageProbePrepareExecutor) Identifier() string { return "claude" }
func (e *usageProbePrepareExecutor) Execute(_ context.Context, auth *Auth, _ cliproxyexecutor.Request, _ cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
	inFlight := e.inFlight.Add(1)
	defer e.inFlight.Add(-1)
	for {
		maxInFlight := e.maxInFlight.Load()
		if inFlight <= maxInFlight || e.maxInFlight.CompareAndSwap(maxInFlight, inFlight) {
			break
		}
	}
	if prepared, _ := auth.Metadata["prepared"].(bool); prepared {
		e.executeCalls.Add(1)
	}
	return cliproxyexecutor.Response{Headers: http.Header{
		claudeRateLimit5hUtilizationHeader: []string{"10"},
	}}, nil
}
func (e *usageProbePrepareExecutor) ExecuteStream(context.Context, *Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (*cliproxyexecutor.StreamResult, error) {
	return nil, nil
}
func (e *usageProbePrepareExecutor) Refresh(context.Context, *Auth) (*Auth, error) { return nil, nil }
func (e *usageProbePrepareExecutor) CountTokens(context.Context, *Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
	return cliproxyexecutor.Response{}, nil
}
func (e *usageProbePrepareExecutor) HttpRequest(context.Context, *Auth, *http.Request) (*http.Response, error) {
	return nil, nil
}
func (e *usageProbePrepareExecutor) ShouldPrepareRequestAuth(auth *Auth) bool {
	prepared, _ := auth.Metadata["prepared"].(bool)
	return !prepared
}
func (e *usageProbePrepareExecutor) PrepareRequestAuth(_ context.Context, auth *Auth) (*Auth, error) {
	e.prepareCalls.Add(1)
	updated := auth.Clone()
	updated.Metadata = map[string]any{"prepared": true}
	return updated, nil
}

func TestProbeUsagePreparesAuthBeforeExecuting(t *testing.T) {
	clientID := "usage-probe-prepare"
	registry.GetGlobalRegistry().RegisterClient(clientID, "claude", []*registry.ModelInfo{{ID: "claude-haiku-4-5"}})
	t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(clientID) })

	exec := &usageProbePrepareExecutor{}
	manager := NewManager(nil, nil, nil)
	manager.executors["claude"] = exec
	manager.auths[clientID] = &Auth{ID: clientID, Provider: "claude", Metadata: map[string]any{}}

	var probes sync.WaitGroup
	probes.Add(2)
	for range 2 {
		go func() {
			defer probes.Done()
			manager.probeUsage(context.Background(), clientID)
		}()
	}
	probes.Wait()

	if got := exec.prepareCalls.Load(); got != 1 {
		t.Fatalf("PrepareRequestAuth calls = %d, want 1", got)
	}
	if got := exec.executeCalls.Load(); got != 1 {
		t.Fatalf("usage probe executions with prepared auth = %d, want 1", got)
	}
	if got := exec.maxInFlight.Load(); got != 1 {
		t.Fatalf("maximum concurrent usage probes = %d, want 1", got)
	}
	current, ok := manager.GetByID(clientID)
	if !ok || current == nil {
		t.Fatal("prepared auth was not saved")
	}
	if prepared, _ := current.Metadata["prepared"].(bool); !prepared {
		t.Fatal("prepared auth metadata was not saved")
	}
}

func TestPickProbeModelReturnsEmptyWithoutPreferredModel(t *testing.T) {
	testCases := []struct {
		name      string
		models    []*registry.ModelInfo
		preferred string
		expected  string
	}{
		{
			name:      "skips nil and empty entries before match",
			models:    []*registry.ModelInfo{nil, {}, {ID: "Claude-HAIKU-4-5"}},
			preferred: "haiku",
			expected:  "Claude-HAIKU-4-5",
		},
		{
			name: "picks lexicographically greatest among multiple matches",
			models: []*registry.ModelInfo{
				{ID: "claude-haiku-4-5-20251001"},
				{ID: "claude-3-5-haiku-20241022"},
				{ID: "claude-haiku-4-5"},
				{ID: "claude-haiku-5-5"},
				{ID: "claude-sonnet-5"},
			},
			preferred: "haiku",
			expected:  "claude-haiku-5-5",
		},
		{
			name:      "rejects valid models without preferred substring",
			models:    []*registry.ModelInfo{{ID: "deepseek-v4-flash"}, {ID: "MiniMax-M3"}},
			preferred: "haiku",
			expected:  "",
		},
		{
			name:      "returns empty for invalid entries",
			models:    []*registry.ModelInfo{nil, {}},
			preferred: "luna",
			expected:  "",
		},
		{
			name:      "returns empty for nil list",
			models:    nil,
			preferred: "haiku",
			expected:  "",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			actual := pickProbeModel(testCase.models, testCase.preferred)
			if actual != testCase.expected {
				t.Fatalf("pickProbeModel() = %q, want %q", actual, testCase.expected)
			}
		})
	}
}

func TestNeedsUsageProbeSkipsDisabledAuth(t *testing.T) {
	now := time.Now()
	testCases := []struct {
		name string
		auth *Auth
		want bool
	}{
		{
			name: "nil auth",
			auth: nil,
			want: false,
		},
		{
			name: "disabled flag",
			auth: &Auth{ID: "a1", Provider: "claude", Disabled: true},
			want: false,
		},
		{
			name: "disabled status",
			auth: &Auth{ID: "a2", Provider: "claude", Status: StatusDisabled},
			want: false,
		},
		{
			name: "copilot without GitHub grant",
			auth: &Auth{Provider: "copilot", Metadata: map[string]any{"access_token": "inference"}},
		},
		{
			name: "copilot API key",
			auth: &Auth{Provider: "copilot", Attributes: map[string]string{AttributeAuthKind: AuthKindAPIKey}, Metadata: map[string]any{"refresh_token": "not-a-grant"}},
		},
		{
			name: "enabled stale auth",
			auth: &Auth{ID: "a3", Provider: "claude", Status: StatusActive},
			want: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := needsUsageProbe(tc.auth, now); got != tc.want {
				t.Fatalf("needsUsageProbe() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestRunUsageRefreshPassSkipsDisabledAuth(t *testing.T) {
	disabledFlagID := "usage-probe-disabled-flag"
	disabledStatusID := "usage-probe-disabled-status"
	enabledID := "usage-probe-enabled"
	for _, id := range []string{disabledFlagID, disabledStatusID, enabledID} {
		registry.GetGlobalRegistry().RegisterClient(id, "claude", []*registry.ModelInfo{{ID: "claude-haiku-4-5"}})
		t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(id) })
	}

	exec := &usageProbePrepareExecutor{}
	manager := NewManager(nil, nil, nil)
	manager.executors["claude"] = exec
	manager.auths[disabledFlagID] = &Auth{ID: disabledFlagID, Provider: "claude", Disabled: true, Metadata: map[string]any{}}
	manager.auths[disabledStatusID] = &Auth{ID: disabledStatusID, Provider: "claude", Status: StatusDisabled, Metadata: map[string]any{}}
	manager.auths[enabledID] = &Auth{ID: enabledID, Provider: "claude", Status: StatusActive, Metadata: map[string]any{}}

	manager.runUsageRefreshPass(context.Background())

	if got := exec.prepareCalls.Load(); got != 1 {
		t.Fatalf("PrepareRequestAuth calls = %d, want 1", got)
	}
	if got := exec.executeCalls.Load(); got != 1 {
		t.Fatalf("Execute calls = %d, want 1", got)
	}
}

type usageProbeStatusError struct {
	statusCode int
	message    string
	retryAfter *time.Duration
	headers    http.Header
}

func (e usageProbeStatusError) Error() string              { return e.message }
func (e usageProbeStatusError) StatusCode() int            { return e.statusCode }
func (e usageProbeStatusError) RetryAfter() *time.Duration { return e.retryAfter }
func (e usageProbeStatusError) Headers() http.Header       { return e.headers }

type usageProbeScriptedExecutor struct {
	executeFn    func(ctx context.Context, auth *Auth, req cliproxyexecutor.Request) (cliproxyexecutor.Response, error)
	prepareCalls atomic.Int32
	executeCalls atomic.Int32
}

func (e *usageProbeScriptedExecutor) Identifier() string { return "claude" }
func (e *usageProbeScriptedExecutor) Execute(ctx context.Context, auth *Auth, req cliproxyexecutor.Request, _ cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
	e.executeCalls.Add(1)
	return e.executeFn(ctx, auth, req)
}
func (e *usageProbeScriptedExecutor) ExecuteStream(context.Context, *Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (*cliproxyexecutor.StreamResult, error) {
	return nil, nil
}
func (e *usageProbeScriptedExecutor) Refresh(context.Context, *Auth) (*Auth, error) {
	return nil, nil
}
func (e *usageProbeScriptedExecutor) CountTokens(context.Context, *Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
	return cliproxyexecutor.Response{}, nil
}
func (e *usageProbeScriptedExecutor) HttpRequest(context.Context, *Auth, *http.Request) (*http.Response, error) {
	return nil, nil
}
func (e *usageProbeScriptedExecutor) ShouldPrepareRequestAuth(*Auth) bool { return false }
func (e *usageProbeScriptedExecutor) PrepareRequestAuth(_ context.Context, auth *Auth) (*Auth, error) {
	e.prepareCalls.Add(1)
	return auth, nil
}

func registerUsageProbeTestModels(t *testing.T, clientID string, modelIDs ...string) {
	t.Helper()
	models := make([]*registry.ModelInfo, 0, len(modelIDs))
	for _, modelID := range modelIDs {
		models = append(models, &registry.ModelInfo{ID: modelID})
	}
	registry.GetGlobalRegistry().RegisterClient(clientID, "claude", models)
	t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(clientID) })
}

func TestProbeUsageClaude429SetsProbeOnlyCooldownUntilRetryAfter(t *testing.T) {
	clientID := "usage-probe-claude-429-retry-after"
	registerUsageProbeTestModels(t, clientID, "claude-haiku-4-5")

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	nowFunc := func() time.Time { return now }
	retryAfter := 2 * time.Hour

	call := 0
	exec := &usageProbeScriptedExecutor{
		executeFn: func(context.Context, *Auth, cliproxyexecutor.Request) (cliproxyexecutor.Response, error) {
			call++
			if call == 1 {
				return cliproxyexecutor.Response{}, usageProbeStatusError{
					statusCode: http.StatusTooManyRequests,
					message:    "rate limit exceeded",
					retryAfter: &retryAfter,
					headers: http.Header{
						claudeRateLimit5hUtilizationHeader: []string{"1.0"},
					},
				}
			}
			return cliproxyexecutor.Response{Headers: http.Header{
				claudeRateLimit5hUtilizationHeader: []string{"0.2"},
			}}, nil
		},
	}

	manager := NewManager(nil, nil, nil)
	manager.executors["claude"] = exec
	manager.auths[clientID] = &Auth{ID: clientID, Provider: "claude", Status: StatusActive, RegistrationEpoch: 1}

	manager.probeUsageAt(context.Background(), clientID, nowFunc)
	if got := exec.executeCalls.Load(); got != 1 {
		t.Fatalf("Execute calls after initial 429 = %d, want 1", got)
	}

	current, ok := manager.GetByID(clientID)
	if !ok || current == nil {
		t.Fatal("auth not found after 429 probe")
	}
	if current.Quota.Exceeded || current.Unavailable || current.Failed != 0 {
		t.Fatalf("probe 429 mutated shared auth state: quota=%+v unavailable=%t failed=%d", current.Quota, current.Unavailable, current.Failed)
	}
	if got := current.RateLimits["5h_utilization"]; got != 100 {
		t.Fatalf("5h_utilization = %v, want 100", got)
	}

	now = now.Add(30 * time.Minute)
	manager.runUsageRefreshPassAt(context.Background(), nowFunc)
	manager.probeUsageAt(context.Background(), clientID, nowFunc)
	if got := exec.executeCalls.Load(); got != 1 {
		t.Fatalf("Execute calls during cooldown = %d, want 1", got)
	}

	now = now.Add(90*time.Minute - time.Second)
	manager.probeUsageAt(context.Background(), clientID, nowFunc)
	if got := exec.executeCalls.Load(); got != 1 {
		t.Fatalf("Execute calls just before cooldown expiry = %d, want 1", got)
	}

	now = now.Add(time.Second)
	manager.probeUsageAt(context.Background(), clientID, nowFunc)
	if got := exec.executeCalls.Load(); got != 2 {
		t.Fatalf("Execute calls after cooldown expiry = %d, want 2", got)
	}
	manager.mu.RLock()
	_, stillTracked := manager.usageProbeCooldowns[clientID]
	manager.mu.RUnlock()
	if stillTracked {
		t.Fatal("expired usage probe cooldown was not cleaned up after non-429 response")
	}
	current, _ = manager.GetByID(clientID)
	if got := current.RateLimits["5h_utilization"]; got != 20 {
		t.Fatalf("5h_utilization after recovery = %v, want 20", got)
	}
}

func TestProbeUsageClaude429WithoutResetHeaderFallsBackToStaleInterval(t *testing.T) {
	clientID := "usage-probe-claude-429-fallback"
	registerUsageProbeTestModels(t, clientID, "claude-haiku-4-5")

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	nowFunc := func() time.Time { return now }

	exec := &usageProbeScriptedExecutor{
		executeFn: func(context.Context, *Auth, cliproxyexecutor.Request) (cliproxyexecutor.Response, error) {
			return cliproxyexecutor.Response{}, usageProbeStatusError{
				statusCode: http.StatusTooManyRequests,
				message:    "rate limit exceeded",
			}
		},
	}

	manager := NewManager(nil, nil, nil)
	manager.executors["claude"] = exec
	manager.auths[clientID] = &Auth{ID: clientID, Provider: "claude", Status: StatusActive, RegistrationEpoch: 1}

	manager.probeUsageAt(context.Background(), clientID, nowFunc)
	if got := exec.executeCalls.Load(); got != 1 {
		t.Fatalf("Execute calls after initial 429 = %d, want 1", got)
	}

	now = now.Add(usageRefreshStaleAfter - time.Second)
	manager.runUsageRefreshPassAt(context.Background(), nowFunc)
	if got := exec.executeCalls.Load(); got != 1 {
		t.Fatalf("Execute calls before fallback expiry = %d, want 1", got)
	}

	now = now.Add(time.Second)
	manager.runUsageRefreshPassAt(context.Background(), nowFunc)
	if got := exec.executeCalls.Load(); got != 2 {
		t.Fatalf("Execute calls at fallback expiry = %d, want 2", got)
	}
}

func TestProbeUsageClaudeSkipsActiveAuthAndProbeModelCooldowns(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	nowFunc := func() time.Time { return now }

	testCases := []struct {
		name      string
		auth      *Auth
		wantCalls int32
	}{
		{
			name: "credential_quota active blocks probe",
			auth: &Auth{
				ID:       "usage-probe-cred-quota",
				Provider: "claude",
				Status:   StatusActive,
				Quota: QuotaState{
					Exceeded:      true,
					Reason:        "credential_quota",
					NextRecoverAt: now.Add(time.Hour),
				},
			},
			wantCalls: 0,
		},
		{
			name: "probe model cooldown blocks probe",
			auth: &Auth{
				ID:       "usage-probe-model-cooldown",
				Provider: "claude",
				Status:   StatusActive,
				Quota: QuotaState{
					Exceeded:      true,
					Reason:        "quota",
					NextRecoverAt: now.Add(time.Hour),
				},
				ModelStates: map[string]*ModelState{
					"claude-haiku-4-5": {
						Status:         StatusError,
						Unavailable:    true,
						NextRetryAfter: now.Add(time.Hour),
						Quota: QuotaState{
							Exceeded:      true,
							Reason:        "quota",
							NextRecoverAt: now.Add(time.Hour),
						},
					},
				},
			},
			wantCalls: 0,
		},
		{
			name: "unrelated model cooldown allows haiku probe",
			auth: &Auth{
				ID:       "usage-probe-other-model-cooldown",
				Provider: "claude",
				Status:   StatusActive,
				Quota: QuotaState{
					Exceeded:      true,
					Reason:        "quota",
					NextRecoverAt: now.Add(time.Hour),
				},
				ModelStates: map[string]*ModelState{
					"claude-sonnet-4-5": {
						Status:         StatusError,
						Unavailable:    true,
						NextRetryAfter: now.Add(time.Hour),
						Quota: QuotaState{
							Exceeded:      true,
							Reason:        "quota",
							NextRecoverAt: now.Add(time.Hour),
						},
					},
				},
			},
			wantCalls: 1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			registerUsageProbeTestModels(t, tc.auth.ID, "claude-haiku-4-5", "claude-sonnet-4-5")
			exec := &usageProbeScriptedExecutor{
				executeFn: func(context.Context, *Auth, cliproxyexecutor.Request) (cliproxyexecutor.Response, error) {
					return cliproxyexecutor.Response{Headers: http.Header{
						claudeRateLimit5hUtilizationHeader: []string{"0.1"},
					}}, nil
				},
			}
			manager := NewManager(nil, nil, nil)
			manager.executors["claude"] = exec
			manager.auths[tc.auth.ID] = tc.auth

			manager.runUsageRefreshPassAt(context.Background(), nowFunc)
			if got := exec.executeCalls.Load(); got != tc.wantCalls {
				t.Fatalf("Execute calls = %d, want %d", got, tc.wantCalls)
			}
		})
	}
}

func TestProbeUsageClaudeCooldownClearedOnDeleteAndEpochChange(t *testing.T) {
	clientID := "usage-probe-claude-epoch"
	registerUsageProbeTestModels(t, clientID, "claude-haiku-4-5")

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	nowFunc := func() time.Time { return now }
	retryAfter := time.Hour

	exec := &usageProbeScriptedExecutor{
		executeFn: func(context.Context, *Auth, cliproxyexecutor.Request) (cliproxyexecutor.Response, error) {
			return cliproxyexecutor.Response{}, usageProbeStatusError{
				statusCode: http.StatusTooManyRequests,
				message:    "rate limit exceeded",
				retryAfter: &retryAfter,
			}
		},
	}

	manager := NewManager(nil, nil, nil)
	manager.executors["claude"] = exec
	manager.auths[clientID] = &Auth{ID: clientID, Provider: "claude", Status: StatusActive, RegistrationEpoch: 1}

	manager.probeUsageAt(context.Background(), clientID, nowFunc)
	if got := exec.executeCalls.Load(); got != 1 {
		t.Fatalf("Execute calls after initial 429 = %d, want 1", got)
	}

	// Replace with a newer registration epoch; stale epoch cooldown must not block.
	manager.auths[clientID] = &Auth{ID: clientID, Provider: "claude", Status: StatusActive, RegistrationEpoch: 2}
	manager.probeUsageAt(context.Background(), clientID, nowFunc)
	if got := exec.executeCalls.Load(); got != 2 {
		t.Fatalf("Execute calls after epoch change = %d, want 2", got)
	}

	if !manager.RemoveIf(context.Background(), clientID, nil) {
		t.Fatal("RemoveIf() = false, want true")
	}
	manager.mu.RLock()
	_, exists := manager.usageProbeCooldowns[clientID]
	manager.mu.RUnlock()
	if exists {
		t.Fatal("usage probe cooldown was not cleared when auth was removed")
	}
}
