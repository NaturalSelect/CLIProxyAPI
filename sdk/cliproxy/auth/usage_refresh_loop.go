package auth

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moego/json"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/copilot"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
	log "github.com/sirupsen/logrus"
)

const (
	// usageRefreshCheckInterval is how often the prober scans all auths for a
	// stale rate-limit snapshot. It matches usageRefreshStaleAfter so each
	// auth is re-probed roughly once every usageRefreshStaleAfter, gated by
	// its own last-refresh timestamp rather than a fixed schedule.
	usageRefreshCheckInterval = 10 * time.Minute
	// usageRefreshStaleAfter is the minimum time that must have elapsed since
	// an auth's RateLimits snapshot was last refreshed (or missing entirely)
	// before the prober is allowed to refresh it again with a probe call.
	usageRefreshStaleAfter = 10 * time.Minute
	// usageRefreshBetweenProbes spaces out consecutive probe calls so a cold
	// start (every auth stale at once) doesn't burst-call every credential.
	usageRefreshBetweenProbes = 5 * time.Second
)

type usageProbeCooldown struct {
	until             time.Time
	registrationEpoch uint64
}

// NOTE: Only probe providers with a known quota endpoint or rate-limit header parser.
var usageRefreshProviders = map[string]bool{
	"claude":         true,
	"codex":          true,
	"antigravity":    true,
	copilot.Provider: true,
}

// NOTE: Starting a new refresh loop cancels the previous run.
func (m *Manager) StartUsageRefresh(parent context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = usageRefreshCheckInterval
	}

	m.mu.Lock()
	cancelPrev := m.usageRefreshCancel
	m.usageRefreshCancel = nil
	m.mu.Unlock()
	if cancelPrev != nil {
		cancelPrev()
	}

	ctx, cancelCtx := context.WithCancel(parent)
	m.mu.Lock()
	m.usageRefreshCancel = cancelCtx
	m.mu.Unlock()

	go m.runUsageRefreshLoop(ctx, interval)
}

// StopUsageRefresh cancels the background usage-refresh loop, if running.
func (m *Manager) StopUsageRefresh() {
	m.mu.Lock()
	cancelPrev := m.usageRefreshCancel
	m.usageRefreshCancel = nil
	m.mu.Unlock()
	if cancelPrev != nil {
		cancelPrev()
	}
}

func (m *Manager) runUsageRefreshLoop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.runUsageRefreshPass(ctx)
		}
	}
}

// runUsageRefreshPass scans all auths once and probes every stale credential,
// sequentially and with a short delay between calls.
func (m *Manager) runUsageRefreshPass(ctx context.Context) {
	m.runUsageRefreshPassAt(ctx, time.Now)
}

func (m *Manager) runUsageRefreshPassAt(ctx context.Context, nowFunc func() time.Time) {
	now := nowFunc()
	m.mu.RLock()
	due := make([]string, 0)
	for id, a := range m.auths {
		if m.shouldProbeUsageLocked(a, now) {
			due = append(due, id)
		}
	}
	m.mu.RUnlock()

	if len(due) == 0 {
		return
	}
	if log.IsLevelEnabled(log.DebugLevel) {
		log.Debugf("usage-refresh prober: %d auth(s) due for a probe", len(due))
	}

	for i, authID := range due {
		if ctx.Err() != nil {
			return
		}
		m.probeUsageAt(ctx, authID, nowFunc)
		if i < len(due)-1 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(usageRefreshBetweenProbes):
			}
		}
	}
}

// needsUsageProbe reports whether auth is an enabled credential from
// usageRefreshProviders whose cached rate-limit snapshot is missing or stale,
// and is not currently unauthorized (probing that would waste a call and could
// surface an error with nothing useful to do about it).
func needsUsageProbe(a *Auth, now time.Time) bool {
	if isAuthDisabled(a) {
		return false
	}
	if !usageRefreshProviders[a.Provider] {
		return false
	}
	if hasUnauthorizedAuthFailure(a) {
		return false
	}
	if a.Provider == copilot.Provider && (a.AuthKind() == AuthKindAPIKey || authMetadataString(a, "refresh_token") == "") {
		return false
	}
	observedAt, ok := parseRateLimitObservedAt(a.RateLimits)
	if !ok {
		return true
	}
	return now.Sub(observedAt) > usageRefreshStaleAfter
}

func (m *Manager) shouldProbeUsageLocked(a *Auth, now time.Time) bool {
	if !needsUsageProbe(a, now) {
		return false
	}
	if a.Provider == "claude" {
		if m.isUsageProbeCoolingDownLocked(a, now) || isClaudeAuthCooldownActive(a, "", now) {
			return false
		}
	}
	return true
}

func (m *Manager) isUsageProbeCoolingDownLocked(a *Auth, now time.Time) bool {
	if a == nil || len(m.usageProbeCooldowns) == 0 {
		return false
	}
	cooldown, ok := m.usageProbeCooldowns[a.ID]
	if !ok || cooldown.registrationEpoch != a.RegistrationEpoch {
		return false
	}
	return cooldown.until.After(now)
}

func (m *Manager) setUsageProbeCooldownLocked(authID string, registrationEpoch uint64, until time.Time) {
	if authID == "" || until.IsZero() {
		return
	}
	if m.usageProbeCooldowns == nil {
		m.usageProbeCooldowns = make(map[string]usageProbeCooldown)
	}
	if existing, ok := m.usageProbeCooldowns[authID]; ok && existing.registrationEpoch == registrationEpoch && existing.until.After(until) {
		return
	}
	m.usageProbeCooldowns[authID] = usageProbeCooldown{
		until:             until,
		registrationEpoch: registrationEpoch,
	}
}

func (m *Manager) isClaudeProbeBlocked(authID string, prepared *Auth, model string, now time.Time) bool {
	if prepared == nil || prepared.Provider != "claude" {
		return false
	}
	m.mu.RLock()
	current := m.auths[authID]
	blocked := current == nil || current.RegistrationEpoch != prepared.RegistrationEpoch ||
		m.isUsageProbeCoolingDownLocked(current, now) || isClaudeAuthCooldownActive(current, model, now)
	m.mu.RUnlock()
	return blocked || isClaudeAuthCooldownActive(prepared, model, now)
}

func isClaudeAuthCooldownActive(a *Auth, model string, now time.Time) bool {
	if a == nil || a.Provider != "claude" {
		return false
	}
	// NOTE: Ignore token expiry so prepareRequestAuth can refresh before probing.
	blocked, _, next := isAuthBlockedForModelWithOptions(context.Background(), a, model, now, true)
	return blocked && next.After(now)
}

func claudeUsageProbeCooldownExpiry(execErr error, now time.Time) time.Time {
	if retryAfter := retryAfterFromError(execErr); retryAfter != nil && *retryAfter > 0 {
		return now.Add(*retryAfter)
	}
	return now.Add(usageRefreshStaleAfter)
}

// probeUsage sends one minimal real request through the auth's executor to
// harvest fresh rate-limit response headers, then applies them the same way
// MarkResult would. It intentionally bypasses MarkResult: a probe failure
// must not trip cooldown/disabled state on a credential that real traffic
// may still be relying on, and the probe itself is not "real" usage worth
// counting toward Success/Failed telemetry. For Claude, HTTP 429 responses
// still record a probe-only cooldown until expiry to avoid repeated calls.
func (m *Manager) probeUsage(ctx context.Context, authID string) {
	m.probeUsageAt(ctx, authID, time.Now)
}

func (m *Manager) probeUsageAt(ctx context.Context, authID string, nowFunc func() time.Time) {
	lockValue, _ := m.usageProbeLocks.LoadOrStore(authID, &sync.Mutex{})
	probeLock, ok := lockValue.(*sync.Mutex)
	if !ok || probeLock == nil {
		return
	}
	probeLock.Lock()
	defer probeLock.Unlock()

	now := nowFunc()
	m.mu.RLock()
	a := m.auths[authID]
	var exec ProviderExecutor
	skip := a == nil
	if a != nil {
		skip = !m.shouldProbeUsageLocked(a, now)
		if !skip {
			a = a.Clone()
			exec = m.executors[executorKeyFromAuth(a)]
		}
	}
	m.mu.RUnlock()

	if skip || a == nil || exec == nil {
		return
	}

	var errPrepare error
	a, errPrepare = m.prepareRequestAuth(ctx, exec, a)
	if errPrepare != nil {
		log.Debugf("usage-refresh prober: prepare auth %s (%s) failed: %v", authID, a.Provider, errPrepare)
		return
	}
	now = nowFunc()
	if a == nil || !needsUsageProbe(a, now) {
		return
	}
	if m.isClaudeProbeBlocked(authID, a, "", now) {
		return
	}

	switch a.Provider {
	case "antigravity":
		m.probeAntigravityUsage(ctx, authID, a, exec)
		return
	case "codex":
		m.probeCodexUsage(ctx, authID, a, exec)
		return
	case copilot.Provider:
		m.probeCopilotUsage(ctx, a, exec)
		return
	}

	req, opts, ok := buildUsageProbeRequest(a)
	if !ok {
		log.Debugf("usage-refresh prober: no probe model available for auth %s (%s)", authID, a.Provider)
		return
	}
	if a.Provider == "claude" && m.isClaudeProbeBlocked(authID, a, req.Model, nowFunc()) {
		log.Debugf("usage-refresh prober: skipping claude auth %s for model %s while in cooldown", authID, req.Model)
		return
	}

	resp, execErr := exec.Execute(ctx, a, req, opts)
	headers := headersFromExecResult(resp, execErr)
	isClaude429 := a.Provider == "claude" && statusCodeFromError(execErr) == http.StatusTooManyRequests
	if !isClaude429 && len(headers) == 0 {
		log.Debugf("usage-refresh prober: probe for auth %s (%s) returned no usage headers (err=%v)", authID, a.Provider, execErr)
		return
	}

	responseAt := nowFunc()
	m.mu.Lock()
	if current := m.auths[authID]; current != nil {
		if a.Provider == "claude" && current.RegistrationEpoch == a.RegistrationEpoch {
			if isClaude429 {
				until := claudeUsageProbeCooldownExpiry(execErr, responseAt)
				m.setUsageProbeCooldownLocked(authID, a.RegistrationEpoch, until)
				log.Debugf("usage-refresh prober: claude auth %s received 429; cooling down probes until %s", authID, until.UTC().Format(time.RFC3339))
			} else if existing, okExisting := m.usageProbeCooldowns[authID]; okExisting && (existing.registrationEpoch != a.RegistrationEpoch || !existing.until.After(responseAt)) {
				delete(m.usageProbeCooldowns, authID)
			}
		}
		if len(headers) > 0 {
			applyRateLimitHeaders(current, headers, responseAt)
		}
	}
	m.mu.Unlock()
}

type copilotUsageFetcher interface {
	FetchCopilotUsage(context.Context, *Auth) (map[string]copilot.MonthlyQuota, error)
}

func (m *Manager) probeCopilotUsage(ctx context.Context, a *Auth, exec ProviderExecutor) {
	fetcher, ok := unwrapProviderExecutor(exec).(copilotUsageFetcher)
	if !ok {
		return
	}
	quotas, err := fetcher.FetchCopilotUsage(m.WithAuthTransport(ctx, a), a)
	if err != nil {
		log.Debugf("usage-refresh prober: copilot auth %s: usage request failed: %v", a.ID, err)
		return
	}
	if len(quotas) == 0 {
		return
	}
	observedAt := time.Now()
	snapshot := make(map[string]any, len(quotas)+1)
	for group, quota := range quotas {
		snapshot[group] = quota
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.auths[a.ID]
	if current != nil && current.RegistrationEpoch == a.RegistrationEpoch && current.CredentialVersion == a.CredentialVersion {
		applyRateLimitSnapshot(current, snapshot, observedAt)
	}
}

// probeCodexUsage fetches a fresh usage snapshot for a codex auth from the
// ChatGPT wham/usage endpoint, which reports both windows without spending a
// model call. Like the other probes, failures are silent aside from a debug
// log: a probe is not "real" traffic and must not affect the auth's
// availability or cooldown state.
func (m *Manager) probeCodexUsage(ctx context.Context, authID string, a *Auth, exec ProviderExecutor) {
	accountID := codexUsageAccountID(a)
	if accountID == "" {
		log.Debugf("usage-refresh prober: codex auth %s has no ChatGPT account id, skipping probe", authID)
		return
	}

	httpReq, errReq := http.NewRequestWithContext(ctx, http.MethodGet, codexUsageURL, nil)
	if errReq != nil {
		log.Debugf("usage-refresh prober: codex auth %s: build usage request error: %v", authID, errReq)
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("User-Agent", codexUsageUserAgent)
	httpReq.Header.Set("Chatgpt-Account-Id", accountID)

	resp, errDo := exec.HttpRequest(ctx, a, httpReq)
	if errDo != nil {
		log.Debugf("usage-refresh prober: codex auth %s: usage request failed: %v", authID, errDo)
		return
	}
	respBody, ok := readProbeResponse(resp)
	if !ok {
		log.Debugf("usage-refresh prober: codex auth %s: usage response not usable", authID)
		return
	}
	snapshot, parsed := parseCodexUsageResponse(respBody)
	if !parsed {
		log.Debugf("usage-refresh prober: probe for auth %s (codex) returned no usage windows", authID)
		return
	}

	m.mu.Lock()
	if current := m.auths[authID]; current != nil {
		applyRateLimitSnapshot(current, snapshot, time.Now())
	}
	m.mu.Unlock()
}

// probeAntigravityUsage fetches a fresh quota snapshot for an antigravity auth
// via the dedicated retrieveUserQuotaSummary endpoint: antigravity does not
// report usage on response headers like Claude (see usageRefreshProviders), so
// it needs its own request/response handling instead of
// buildUsageProbeRequest's Execute()+headers path. Like the other probes,
// failures are silent aside from a debug log: a probe is not "real" traffic
// and must not affect the auth's availability or cooldown state.
func (m *Manager) probeAntigravityUsage(ctx context.Context, authID string, a *Auth, exec ProviderExecutor) {
	projectID := antigravityQuotaProjectID(a)
	if projectID == "" {
		log.Debugf("usage-refresh prober: antigravity auth %s has no project_id yet, skipping probe", authID)
		return
	}

	body, errMarshal := json.Marshal(map[string]string{"project": projectID})
	if errMarshal != nil {
		log.Debugf("usage-refresh prober: antigravity auth %s: marshal quota request error: %v", authID, errMarshal)
		return
	}

	var groups []AntigravityQuotaGroup
	for _, base := range antigravityQuotaBaseURLCandidates(a) {
		httpReq, errReq := http.NewRequestWithContext(ctx, http.MethodPost, base+antigravityQuotaPath, bytes.NewReader(body))
		if errReq != nil {
			log.Debugf("usage-refresh prober: antigravity auth %s: build quota request error: %v", authID, errReq)
			continue
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, errDo := exec.HttpRequest(ctx, a, httpReq)
		if errDo != nil {
			log.Debugf("usage-refresh prober: antigravity auth %s: quota request to %s failed: %v", authID, base, errDo)
			continue
		}
		respBody, ok := readProbeResponse(resp)
		if !ok {
			log.Debugf("usage-refresh prober: antigravity auth %s: quota response from %s not usable", authID, base)
			continue
		}
		if g, parsed := parseAntigravityQuotaSummary(respBody); parsed {
			groups = g
			break
		}
	}

	if len(groups) == 0 {
		log.Debugf("usage-refresh prober: probe for auth %s (antigravity) returned no usage groups", authID)
		return
	}

	m.mu.Lock()
	if current := m.auths[authID]; current != nil {
		SetAntigravityQuotaGroups(current, groups, time.Now())
	}
	m.mu.Unlock()
}

// readProbeResponse reads and closes resp's body, reporting ok=false for a
// nil response, a non-2xx status, or a body read error.
func readProbeResponse(resp *http.Response) ([]byte, bool) {
	if resp == nil {
		return nil, false
	}
	defer func() {
		if errClose := resp.Body.Close(); errClose != nil {
			log.Debugf("usage-refresh prober: close probe response body error: %v", errClose)
		}
	}()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, false
	}
	data, errRead := io.ReadAll(resp.Body)
	if errRead != nil {
		return nil, false
	}
	return data, true
}

// buildUsageProbeRequest constructs a minimal native-format request for the
// auth's provider, using only a provider-specific low-cost probe model from
// the models currently registered for this auth (see internal/registry, the
// same source GET /v8/management/credentials/models reads from). It reports
// ok=false when no safe probe model is registered, in which case the caller
// skips the probe rather than falling back to an arbitrary business model.
//
// It uses a real, un-cached provider call (not a token-count/local endpoint):
// Claude's count_tokens endpoint is not confirmed to return the same
// Anthropic-Ratelimit-Unified-* headers as a real Messages call, so it is not
// a reliable header source.
func buildUsageProbeRequest(a *Auth) (cliproxyexecutor.Request, cliproxyexecutor.Options, bool) {
	models := registry.GetGlobalRegistry().GetModelsForClient(a.ID)
	if len(models) == 0 {
		return cliproxyexecutor.Request{}, cliproxyexecutor.Options{}, false
	}

	switch a.Provider {
	case "claude":
		model := pickProbeModel(models, "haiku")
		if model == "" {
			return cliproxyexecutor.Request{}, cliproxyexecutor.Options{}, false
		}
		req := cliproxyexecutor.Request{
			Model:   model,
			Payload: []byte(`{"max_tokens":8,"messages":[{"role":"user","content":"hi"}]}`),
		}
		opts := cliproxyexecutor.Options{
			SourceFormat:   sdktranslator.FormatClaude,
			ResponseFormat: sdktranslator.FormatClaude,
		}
		return req, opts, true
	default:
		return cliproxyexecutor.Request{}, cliproxyexecutor.Options{}, false
	}
}

// pickProbeModel returns the lexicographically greatest model ID that contains
// preferred using a case-insensitive substring match, which favors the newest
// version when several match. It returns an empty string when no safe probe
// model is registered instead of falling back to an arbitrary model.
func pickProbeModel(models []*registry.ModelInfo, preferred string) string {
	newest := ""
	for _, m := range models {
		if m == nil || m.ID == "" {
			continue
		}
		if strings.Contains(strings.ToLower(m.ID), preferred) && m.ID > newest {
			newest = m.ID
		}
	}
	return newest
}
