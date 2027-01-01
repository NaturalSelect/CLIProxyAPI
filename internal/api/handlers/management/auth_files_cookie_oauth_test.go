package management

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MoeForge/moego/json"
	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/claude"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

type stubClaudeCookieOAuthService struct {
	authorizeFunc func(ctx context.Context, sessionKey string, opts claude.CookieAuthOptions) (*claude.ClaudeAuthBundle, string, error)
}

func (s *stubClaudeCookieOAuthService) AuthorizeWithSessionKey(ctx context.Context, sessionKey string, opts claude.CookieAuthOptions) (*claude.ClaudeAuthBundle, string, error) {
	return s.authorizeFunc(ctx, sessionKey, opts)
}

func (s *stubClaudeCookieOAuthService) CreateTokenStorage(bundle *claude.ClaudeAuthBundle) *claude.ClaudeTokenStorage {
	return (&claude.ClaudeAuth{}).CreateTokenStorage(bundle)
}

func newTestCookieAuthHandler(t *testing.T) (*Handler, string) {
	t.Helper()
	authDir := t.TempDir()
	cfg := &config.Config{
		AuthDir: authDir,
	}
	h := NewHandler(cfg, "", nil)
	return h, authDir
}

func performCookieAuthRequest(h *Handler, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v8/management/oauth/cookie-auth", bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	h.CookieAuthV8(c)
	return rec
}

func TestCookieAuthV8_SuccessAndPersistsWithoutSessionKey(t *testing.T) {
	h, authDir := newTestCookieAuthHandler(t)
	origFactory := newClaudeCookieOAuthService
	t.Cleanup(func() { newClaudeCookieOAuthService = origFactory })

	var capturedKey string
	var capturedOpts claude.CookieAuthOptions
	newClaudeCookieOAuthService = func(_ *config.Config, _ string) claudeCookieOAuthService {
		return &stubClaudeCookieOAuthService{
			authorizeFunc: func(_ context.Context, sessionKey string, opts claude.CookieAuthOptions) (*claude.ClaudeAuthBundle, string, error) {
				capturedKey = sessionKey
				capturedOpts = opts
				return &claude.ClaudeAuthBundle{
					TokenData: claude.ClaudeTokenData{
						AccessToken:      "sk-ant-oat01-access",
						RefreshToken:     "sk-ant-ort01-refresh",
						Email:            "cookie@example.com",
						AccountUUID:      "acc-123",
						OrganizationUUID: "org-456",
						Expire:           "2026-12-16T00:00:00Z",
					},
					DeviceIDs:   []string{"dev-1"},
					LastRefresh: "2026-12-15T16:00:00Z",
				}, claude.ClaudeOAuthScope, nil
			},
		}
	}

	rec := performCookieAuthRequest(h, `{"session_key":"sk-ant-sid01-secret-cookie"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if capturedKey != "sk-ant-sid01-secret-cookie" || capturedOpts.SetupToken {
		t.Fatalf("unexpected authorize args: key=%q opts=%+v", capturedKey, capturedOpts)
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp["status"] != "ok" || resp["email"] != "cookie@example.com" || resp["setup_token"] != false {
		t.Fatalf("unexpected response: %v", resp)
	}

	authFile, _ := resp["auth_file"].(string)
	if authFile == "" {
		t.Fatalf("expected non-empty auth_file in response: %v", resp)
	}
	if !strings.HasPrefix(authFile, authDir) {
		t.Fatalf("expected auth_file under %s, got %s", authDir, authFile)
	}
	rawSaved, err := os.ReadFile(authFile)
	if err != nil {
		t.Fatalf("read saved auth file: %v", err)
	}
	if bytes.Contains(rawSaved, []byte("sk-ant-sid01-secret-cookie")) {
		t.Fatalf("saved auth file must not contain sessionKey")
	}
	if !bytes.Contains(rawSaved, []byte("sk-ant-oat01-access")) {
		t.Fatalf("saved auth file missing access_token: %s", string(rawSaved))
	}
}

func TestCookieAuthV8_SetupTokenAndCodeAlias(t *testing.T) {
	h, _ := newTestCookieAuthHandler(t)
	origFactory := newClaudeCookieOAuthService
	t.Cleanup(func() { newClaudeCookieOAuthService = origFactory })

	var capturedOpts claude.CookieAuthOptions
	newClaudeCookieOAuthService = func(_ *config.Config, _ string) claudeCookieOAuthService {
		return &stubClaudeCookieOAuthService{
			authorizeFunc: func(_ context.Context, _ string, opts claude.CookieAuthOptions) (*claude.ClaudeAuthBundle, string, error) {
				capturedOpts = opts
				return &claude.ClaudeAuthBundle{
					TokenData: claude.ClaudeTokenData{
						AccessToken:      "sk-ant-oat01-setup",
						RefreshToken:     "sk-ant-ort01-setup",
						Email:            "setup@example.com",
						AccountUUID:      "acc-setup",
						OrganizationUUID: "org-setup",
						Expire:           "2026-12-16T00:00:00Z",
					},
				}, "user:inference", nil
			},
		}
	}

	rec := performCookieAuthRequest(h, `{"code":"sk-ant-sid01-alias","scope":"inference"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !capturedOpts.SetupToken {
		t.Fatalf("expected SetupToken=true")
	}

	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["setup_token"] != true || resp["scope"] != "user:inference" {
		t.Fatalf("unexpected response: %v", resp)
	}
	savedPath, _ := resp["auth_file"].(string)
	rawSaved, err := os.ReadFile(filepath.Clean(savedPath))
	if err != nil {
		t.Fatalf("read saved auth file: %v", err)
	}
	var savedJSON map[string]any
	_ = json.Unmarshal(rawSaved, &savedJSON)
	if savedJSON["is_setup_token"] != true {
		t.Fatalf("expected is_setup_token=true in saved file, got %v", savedJSON)
	}
}

func TestCookieAuthV8_ValidationAndUpstreamError(t *testing.T) {
	h, _ := newTestCookieAuthHandler(t)

	for _, tc := range []struct {
		name string
		body string
		code int
	}{
		{name: "empty body", body: "", code: http.StatusBadRequest},
		{name: "missing session_key", body: `{}`, code: http.StatusBadRequest},
		{name: "conflicting key and code", body: `{"session_key":"a","code":"b"}`, code: http.StatusBadRequest},
		{name: "invalid scope", body: `{"session_key":"a","scope":"admin"}`, code: http.StatusBadRequest},
		{name: "conflicting scope and setup_token", body: `{"session_key":"a","scope":"full","setup_token":true}`, code: http.StatusBadRequest},
		{name: "invalid proxy_url", body: `{"session_key":"a","proxy_url":"not-a-url"}`, code: http.StatusBadRequest},
		{name: "unsupported provider", body: `{"session_key":"a","provider":"codex"}`, code: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := performCookieAuthRequest(h, tc.body)
			if rec.Code != tc.code {
				t.Fatalf("expected %d, got %d: %s", tc.code, rec.Code, rec.Body.String())
			}
		})
	}

	origFactory := newClaudeCookieOAuthService
	t.Cleanup(func() { newClaudeCookieOAuthService = origFactory })
	newClaudeCookieOAuthService = func(_ *config.Config, _ string) claudeCookieOAuthService {
		return &stubClaudeCookieOAuthService{
			authorizeFunc: func(_ context.Context, _ string, _ claude.CookieAuthOptions) (*claude.ClaudeAuthBundle, string, error) {
				return nil, "", errors.New("upstream failed")
			},
		}
	}
	rec := performCookieAuthRequest(h, `{"session_key":"sk-ant-sid01-fail"}`)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCookieAuthV8ReauthorizationRequiresMatchingOrganization(t *testing.T) {
	dir := t.TempDir()
	manager := coreauth.NewManager(nil, nil, nil)
	h := NewHandler(&config.Config{AuthDir: dir}, "", manager)
	const name = "custom.json"
	target := &coreauth.Auth{
		ID:       name,
		FileName: name,
		Provider: "claude",
		Metadata: map[string]any{"account_uuid": "account", "organization_uuid": "original"},
	}
	if _, err := manager.Register(t.Context(), target); err != nil {
		t.Fatal(err)
	}

	org := "different"
	origFactory := newClaudeCookieOAuthService
	t.Cleanup(func() { newClaudeCookieOAuthService = origFactory })
	newClaudeCookieOAuthService = func(*config.Config, string) claudeCookieOAuthService {
		return &stubClaudeCookieOAuthService{
			authorizeFunc: func(context.Context, string, claude.CookieAuthOptions) (*claude.ClaudeAuthBundle, string, error) {
				return &claude.ClaudeAuthBundle{TokenData: claude.ClaudeTokenData{
					Email: "test@example.com", AccountUUID: "account", OrganizationUUID: org,
				}}, claude.ClaudeOAuthScope, nil
			},
		}
	}
	const body = `{"name":"custom.json","session_key":"test"}`
	if rec := performCookieAuthRequest(h, body); rec.Code != http.StatusConflict {
		t.Fatalf("different organization: got %d, want 409", rec.Code)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("rejected login changed credential directory: %v, %v", files, err)
	}

	org = "original"
	if rec := performCookieAuthRequest(h, body); rec.Code != http.StatusOK {
		t.Fatalf("matching organization: got %d, want 200", rec.Code)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != name {
		t.Fatalf("expected only the target file: %v, %v", files, err)
	}
}
