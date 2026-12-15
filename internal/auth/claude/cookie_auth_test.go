package claude

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/MoeForge/moego/json"
)

func jsonHTTPResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestAuthorizeWithSessionKey_FullScopeAndTeamOrgSelection(t *testing.T) {
	auth := NewClaudeAuth(nil)
	var authorizeScope string
	var tokenReqBody map[string]any
	var profileCalled bool

	auth.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://claude.ai/api/organizations":
				cookie, err := req.Cookie("sessionKey")
				if err != nil || cookie.Value != "sk-ant-sid01-test-key" {
					t.Fatalf("unexpected sessionKey cookie: %v, err=%v", cookie, err)
				}
				return jsonHTTPResponse(http.StatusOK, `[
					{"uuid":"org-personal","name":"Personal","raven_type":null},
					{"uuid":"org-team","name":"Team Org","raven_type":"team"}
				]`), nil

			case "https://claude.ai/v1/oauth/org-team/authorize":
				cookie, err := req.Cookie("sessionKey")
				if err != nil || cookie.Value != "sk-ant-sid01-test-key" {
					t.Fatalf("unexpected sessionKey cookie in authorize: %v, err=%v", cookie, err)
				}
				if req.Header.Get("Origin") != "https://claude.ai" {
					t.Fatalf("expected Origin https://claude.ai, got %q", req.Header.Get("Origin"))
				}
				if req.Header.Get("Referer") != "https://claude.ai/new" {
					t.Fatalf("expected Referer https://claude.ai/new, got %q", req.Header.Get("Referer"))
				}
				raw, _ := io.ReadAll(req.Body)
				var payload map[string]any
				if err := json.Unmarshal(raw, &payload); err != nil {
					t.Fatalf("unmarshal authorize body: %v", err)
				}
				authorizeScope, _ = payload["scope"].(string)
				if payload["redirect_uri"] != "https://platform.claude.com/oauth/code/callback" {
					t.Fatalf("unexpected redirect_uri: %v", payload["redirect_uri"])
				}
				if payload["organization_uuid"] != "org-team" {
					t.Fatalf("unexpected organization_uuid: %v", payload["organization_uuid"])
				}
				return jsonHTTPResponse(http.StatusOK, `{"redirect_uri":"https://platform.claude.com/oauth/code/callback?code=AUTH123&state=STATE456"}`), nil

			case "https://platform.claude.com/v1/oauth/token":
				raw, _ := io.ReadAll(req.Body)
				if err := json.Unmarshal(raw, &tokenReqBody); err != nil {
					t.Fatalf("unmarshal token body: %v", err)
				}
				return jsonHTTPResponse(http.StatusOK, `{
					"access_token":"sk-ant-oat01-access",
					"refresh_token":"sk-ant-ort01-refresh",
					"expires_in":28800,
					"account":{"uuid":"acc-1","email_address":"user@example.com"}
				}`), nil

			case "https://api.anthropic.com/api/oauth/profile":
				profileCalled = true
				return jsonHTTPResponse(http.StatusOK, `{
					"account":{"uuid":"acc-1","email":"user@example.com"},
					"organization":{"uuid":"","name":"Team Org","organization_type":"claude_team","rate_limit_tier":"default_claude_max_5x"}
				}`), nil

			case "https://api.anthropic.com/api/oauth/claude_cli/roles":
				return jsonHTTPResponse(http.StatusOK, `{}`), nil

			default:
				t.Fatalf("unexpected URL: %s", req.URL.String())
				return nil, nil
			}
		}),
	})

	bundle, scope, err := auth.AuthorizeWithSessionKey(context.Background(), "  sk-ant-sid01-test-key  ", CookieAuthOptions{})
	if err != nil {
		t.Fatalf("AuthorizeWithSessionKey failed: %v", err)
	}
	if scope != ClaudeOAuthScope {
		t.Fatalf("expected scope %q, got %q", ClaudeOAuthScope, scope)
	}
	if authorizeScope != ClaudeOAuthScope {
		t.Fatalf("expected authorize scope %q, got %q", ClaudeOAuthScope, authorizeScope)
	}
	if !profileCalled {
		t.Fatalf("expected profile lookup for full OAuth mode")
	}
	if tokenReqBody["code"] != "AUTH123" || tokenReqBody["state"] != "STATE456" {
		t.Fatalf("unexpected token exchange code/state: %v", tokenReqBody)
	}
	if tokenReqBody["redirect_uri"] != "https://platform.claude.com/oauth/code/callback" {
		t.Fatalf("unexpected token exchange redirect_uri: %v", tokenReqBody["redirect_uri"])
	}
	if bundle.TokenData.AccessToken != "sk-ant-oat01-access" {
		t.Fatalf("unexpected access token: %q", bundle.TokenData.AccessToken)
	}
	if bundle.TokenData.RefreshToken != "sk-ant-ort01-refresh" {
		t.Fatalf("unexpected refresh token: %q", bundle.TokenData.RefreshToken)
	}
	if bundle.TokenData.OrganizationUUID != "org-team" {
		t.Fatalf("expected fallback OrganizationUUID org-team, got %q", bundle.TokenData.OrganizationUUID)
	}
	if bundle.TokenData.Email != "user@example.com" || bundle.TokenData.AccountUUID != "acc-1" {
		t.Fatalf("unexpected account identity: %+v", bundle.TokenData)
	}
}

func TestAuthorizeWithSessionKey_SetupTokenSkipsProfile(t *testing.T) {
	auth := NewClaudeAuth(nil)
	var authorizeScope string

	auth.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://claude.ai/api/organizations":
				return jsonHTTPResponse(http.StatusOK, `[{"uuid":"org-1","name":"Only Org","raven_type":null}]`), nil
			case "https://claude.ai/v1/oauth/org-1/authorize":
				raw, _ := io.ReadAll(req.Body)
				var payload map[string]any
				_ = json.Unmarshal(raw, &payload)
				authorizeScope, _ = payload["scope"].(string)
				return jsonHTTPResponse(http.StatusOK, `{"redirect_uri":"https://platform.claude.com/oauth/code/callback?code=CODE1"}`), nil
			case "https://platform.claude.com/v1/oauth/token":
				return jsonHTTPResponse(http.StatusOK, `{
					"access_token":"sk-ant-oat01-setup",
					"refresh_token":"sk-ant-ort01-setup",
					"expires_in":28800,
					"organization":{"uuid":"org-token"},
					"account":{"uuid":"acc-2","email_address":"setup@example.com"}
				}`), nil
			case "https://api.anthropic.com/api/oauth/profile", "https://api.anthropic.com/api/oauth/claude_cli/roles":
				t.Fatalf("profile/roles should not be called in setup-token mode")
				return nil, nil
			default:
				t.Fatalf("unexpected URL: %s", req.URL.String())
				return nil, nil
			}
		}),
	})

	bundle, scope, err := auth.AuthorizeWithSessionKey(context.Background(), "sk-ant-sid01-setup", CookieAuthOptions{SetupToken: true})
	if err != nil {
		t.Fatalf("AuthorizeWithSessionKey failed: %v", err)
	}
	if scope != "user:inference" || authorizeScope != "user:inference" {
		t.Fatalf("expected user:inference scope, got returned=%q sent=%q", scope, authorizeScope)
	}
	if bundle.TokenData.OrganizationUUID != "org-token" {
		t.Fatalf("expected org-token from token response, got %q", bundle.TokenData.OrganizationUUID)
	}
}

func TestAuthorizeWithSessionKey_Errors(t *testing.T) {
	auth := NewClaudeAuth(nil)
	if _, _, err := auth.AuthorizeWithSessionKey(context.Background(), "   ", CookieAuthOptions{}); err == nil {
		t.Fatalf("expected error for empty sessionKey")
	}

	auth.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return jsonHTTPResponse(http.StatusUnauthorized, `{"error":"unauthorized"}`), nil
		}),
	})
	if _, _, err := auth.AuthorizeWithSessionKey(context.Background(), "sk-ant-sid01-bad", CookieAuthOptions{}); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 error, got %v", err)
	}

	auth.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://claude.ai/api/organizations":
				return jsonHTTPResponse(http.StatusOK, `[]`), nil
			default:
				return nil, nil
			}
		}),
	})
	if _, _, err := auth.AuthorizeWithSessionKey(context.Background(), "sk-ant-sid01-empty-orgs", CookieAuthOptions{}); err == nil || !strings.Contains(err.Error(), "no organizations found") {
		t.Fatalf("expected no organizations found error, got %v", err)
	}
}
