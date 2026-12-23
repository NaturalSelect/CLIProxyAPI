package copilot

import (
	"context"
	"math"
	"net/http"
	"time"
)

const PremiumInteractions = "premium_interactions"

type MonthlyQuota struct {
	Percent int    `json:"percent"`
	ResetAt string `json:"reset_at,omitempty"`
}

type quotaSnapshot struct {
	Unlimited        bool     `json:"unlimited"`
	PercentRemaining *float64 `json:"percent_remaining"`
	Entitlement      float64  `json:"entitlement"`
	Remaining        *float64 `json:"remaining"`
	QuotaRemaining   *float64 `json:"quota_remaining"`
	QuotaResetAt     int64    `json:"quota_reset_at"`
}

func (q quotaSnapshot) usedPercent() (int, bool) {
	if q.Unlimited {
		return 0, false
	}
	if q.PercentRemaining != nil {
		return int(math.Round(100 - *q.PercentRemaining)), true
	}
	remaining := q.Remaining
	if remaining == nil {
		remaining = q.QuotaRemaining
	}
	if remaining == nil || q.Entitlement <= 0 {
		return 0, false
	}
	return int(math.Round(100 * (1 - *remaining/q.Entitlement))), true
}

func FetchUsage(ctx context.Context, client *http.Client, githubToken string) (map[string]MonthlyQuota, error) {
	var user struct {
		Snapshots        map[string]quotaSnapshot `json:"quota_snapshots"`
		ResetDateUTC     string                   `json:"quota_reset_date_utc"`
		ResetDate        string                   `json:"quota_reset_date"`
		MonthlyQuotas    map[string]float64       `json:"monthly_quotas"`
		LimitedQuotas    map[string]float64       `json:"limited_user_quotas"`
		LimitedResetDate string                   `json:"limited_user_reset_date"`
	}
	if err := RequestJSON(ctx, client, userURL, githubToken, nil, &user); err != nil {
		return nil, err
	}
	resetAt := monthlyResetAt(user.ResetDateUTC, user.ResetDate, user.LimitedResetDate)
	quotas := make(map[string]MonthlyQuota)
	for _, group := range []string{PremiumInteractions, "chat", "completions"} {
		snapshot, ok := user.Snapshots[group]
		if !ok {
			// NOTE: Free accounts can report limits and remaining counts in separate maps.
			if remaining, limited := user.LimitedQuotas[group]; limited {
				snapshot = quotaSnapshot{Entitlement: user.MonthlyQuotas[group], Remaining: &remaining}
			}
		}
		percent, ok := snapshot.usedPercent()
		if !ok {
			continue
		}
		quota := MonthlyQuota{Percent: percent, ResetAt: resetAt}
		if snapshot.QuotaResetAt > 0 {
			quota.ResetAt = time.Unix(snapshot.QuotaResetAt, 0).UTC().Format(time.RFC3339)
		}
		quotas[group] = quota
	}
	return quotas, nil
}

func monthlyResetAt(dates ...string) string {
	for _, date := range dates {
		for _, layout := range []string{time.RFC3339, time.DateOnly} {
			if reset, err := time.Parse(layout, date); err == nil {
				return reset.UTC().Format(time.RFC3339)
			}
		}
	}
	return ""
}
