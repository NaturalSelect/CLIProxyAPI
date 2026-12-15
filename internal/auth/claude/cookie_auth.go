package claude

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MoeForge/moego/json"
	log "github.com/sirupsen/logrus"
)

const (
	claudeCookieAuthBaseURL = "https://claude.ai"
	claudeCookieRedirectURI = "https://platform.claude.com/oauth/code/callback"
	claudeSetupTokenScope   = "user:inference"
	claudeCookieAuthTimeout = 60 * time.Second
	claudeSessionCookieName = "sessionKey"
)

// CookieAuthOptions configures session-cookie-based Claude OAuth authorization.
type CookieAuthOptions struct {
	SetupToken bool
}

type cookieOrganization struct {
	UUID      string  `json:"uuid"`
	Name      string  `json:"name"`
	RavenType *string `json:"raven_type"`
}

type cookieAuthorizeRequest struct {
	ResponseType        string `json:"response_type"`
	ClientID            string `json:"client_id"`
	OrganizationUUID    string `json:"organization_uuid"`
	RedirectURI         string `json:"redirect_uri"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
}

type cookieAuthorizeResponse struct {
	RedirectURI string `json:"redirect_uri"`
}

// AuthorizeWithSessionKey performs the 3-step Claude sessionKey cookie OAuth flow:
// 1. Resolve organization UUID from claude.ai/api/organizations
// 2. Request an authorization code from claude.ai/v1/oauth/{orgUUID}/authorize
// 3. Exchange the authorization code for OAuth tokens at platform.claude.com/v1/oauth/token
func (o *ClaudeAuth) AuthorizeWithSessionKey(ctx context.Context, sessionKey string, opts CookieAuthOptions) (*ClaudeAuthBundle, string, error) {
	if o.httpClient == nil {
		return nil, "", fmt.Errorf("claude cookie auth: HTTP client is nil")
	}
	trimmedKey := strings.TrimSpace(sessionKey)
	if trimmedKey == "" {
		return nil, "", fmt.Errorf("session_key is required")
	}

	reqCtx, cancel := context.WithTimeout(ctx, claudeCookieAuthTimeout)
	defer cancel()

	orgUUID, err := o.fetchCookieOrganizationUUID(reqCtx, trimmedKey)
	if err != nil {
		return nil, "", fmt.Errorf("failed to get organization info: %w", err)
	}

	pkceCodes, err := GeneratePKCECodes()
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate PKCE codes: %w", err)
	}
	state, err := GenerateState()
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate state: %w", err)
	}

	scope := ClaudeOAuthScope
	if opts.SetupToken {
		scope = claudeSetupTokenScope
	}

	authCode, err := o.authorizeWithSessionCookie(reqCtx, trimmedKey, orgUUID, scope, pkceCodes.CodeChallenge, state)
	if err != nil {
		return nil, "", fmt.Errorf("failed to get authorization code: %w", err)
	}

	bundle, err := o.exchangeCodeForTokensWithRedirect(reqCtx, authCode, state, claudeCookieRedirectURI, pkceCodes, !opts.SetupToken)
	if err != nil {
		return nil, "", fmt.Errorf("failed to exchange code: %w", err)
	}

	if strings.TrimSpace(bundle.TokenData.OrganizationUUID) == "" {
		bundle.TokenData.OrganizationUUID = orgUUID
	}
	return bundle, scope, nil
}

func (o *ClaudeAuth) fetchCookieOrganizationUUID(ctx context.Context, sessionKey string) (string, error) {
	targetURL := claudeCookieAuthBaseURL + "/api/organizations"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", fmt.Errorf("create organizations request: %w", err)
	}
	req.AddCookie(&http.Cookie{
		Name:  claudeSessionCookieName,
		Value: sessionKey,
	})

	resp, err := o.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer func() {
		if errClose := resp.Body.Close(); errClose != nil {
			log.Errorf("failed to close organizations response body: %v", errClose)
		}
	}()

	body, err := readClaudeOAuthResponseBody(resp)
	if err != nil {
		return "", fmt.Errorf("read organizations response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("failed to get organizations: status %d", resp.StatusCode)
	}

	var orgs []cookieOrganization
	if err := json.Unmarshal(body, &orgs); err != nil {
		return "", fmt.Errorf("parse organizations response: %w", err)
	}
	return selectCookieOrganizationUUID(orgs)
}

func selectCookieOrganizationUUID(orgs []cookieOrganization) (string, error) {
	if len(orgs) == 0 {
		return "", fmt.Errorf("no organizations found")
	}
	if len(orgs) == 1 {
		if uuid := strings.TrimSpace(orgs[0].UUID); uuid != "" {
			return uuid, nil
		}
		return "", fmt.Errorf("organization uuid is empty")
	}
	for _, org := range orgs {
		if org.RavenType != nil && *org.RavenType == "team" {
			if uuid := strings.TrimSpace(org.UUID); uuid != "" {
				return uuid, nil
			}
		}
	}
	for _, org := range orgs {
		if uuid := strings.TrimSpace(org.UUID); uuid != "" {
			return uuid, nil
		}
	}
	return "", fmt.Errorf("organization uuid is empty")
}

func (o *ClaudeAuth) authorizeWithSessionCookie(ctx context.Context, sessionKey, orgUUID, scope, codeChallenge, state string) (string, error) {
	authURL := fmt.Sprintf("%s/v1/oauth/%s/authorize", claudeCookieAuthBaseURL, url.PathEscape(orgUUID))
	payload := cookieAuthorizeRequest{
		ResponseType:        "code",
		ClientID:            ClientID,
		OrganizationUUID:    orgUUID,
		RedirectURI:         claudeCookieRedirectURI,
		Scope:               scope,
		State:               state,
		CodeChallenge:       codeChallenge,
		CodeChallengeMethod: "S256",
	}

	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal authorize request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, authURL, strings.NewReader(string(jsonBody)))
	if err != nil {
		return "", fmt.Errorf("create authorize request: %w", err)
	}
	req.AddCookie(&http.Cookie{
		Name:  claudeSessionCookieName,
		Value: sessionKey,
	})
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Origin", "https://claude.ai")
	req.Header.Set("Referer", "https://claude.ai/new")
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer func() {
		if errClose := resp.Body.Close(); errClose != nil {
			log.Errorf("failed to close authorize response body: %v", errClose)
		}
	}()

	body, err := readClaudeOAuthResponseBody(resp)
	if err != nil {
		return "", fmt.Errorf("read authorize response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("failed to get authorization code: status %d", resp.StatusCode)
	}

	var result cookieAuthorizeResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("parse authorize response: %w", err)
	}
	if strings.TrimSpace(result.RedirectURI) == "" {
		return "", fmt.Errorf("no redirect_uri in response")
	}

	parsedURL, err := url.Parse(result.RedirectURI)
	if err != nil {
		return "", fmt.Errorf("failed to parse redirect_uri: %w", err)
	}
	queryParams := parsedURL.Query()
	authCode := queryParams.Get("code")
	if authCode == "" {
		return "", fmt.Errorf("no authorization code in redirect_uri")
	}
	if responseState := queryParams.Get("state"); responseState != "" {
		return authCode + "#" + responseState, nil
	}
	return authCode, nil
}
