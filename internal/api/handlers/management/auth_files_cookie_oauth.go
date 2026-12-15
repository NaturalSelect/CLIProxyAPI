package management

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/MoeForge/moego/json"
	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/claude"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/clienterror"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	log "github.com/sirupsen/logrus"
)

type claudeCookieOAuthService interface {
	AuthorizeWithSessionKey(ctx context.Context, sessionKey string, opts claude.CookieAuthOptions) (*claude.ClaudeAuthBundle, string, error)
	CreateTokenStorage(bundle *claude.ClaudeAuthBundle) *claude.ClaudeTokenStorage
}

var newClaudeCookieOAuthService = func(cfg *config.Config, proxyURL string) claudeCookieOAuthService {
	return claude.NewClaudeAuthWithProxyURL(cfg, proxyURL)
}

type cookieAuthRequest struct {
	Provider     string `json:"provider"`
	SessionKey   string `json:"session_key"`
	Code         string `json:"code"`
	ProxyURL     string `json:"proxy_url"`
	ProxyURLDash string `json:"proxy-url"`
	Scope        string `json:"scope"`
	SetupToken   *bool  `json:"setup_token"`
	Name         string `json:"name"`
	TargetAuthID string `json:"target_auth_id"`
	AuthID       string `json:"auth_id"`
	AuthIndex    string `json:"auth_index"`
	Verify       *bool  `json:"verify"`
	VerifyModel  string `json:"verify_model"`
}

// CookieAuthV8 authorizes a Claude credential from a sessionKey cookie (sk-ant-sid...)
// and persists the resulting OAuth token storage.
func (h *Handler) CookieAuthV8(c *gin.Context) {
	if c.Request == nil || c.Request.Body == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "request body is required"})
		return
	}
	rawBody, errRead := io.ReadAll(c.Request.Body)
	if errRead != nil {
		c.JSON(clienterror.HTTPStatusFromErrorOr(errRead, http.StatusBadRequest), gin.H{"error": "invalid request body"})
		return
	}
	if len(bytes.TrimSpace(rawBody)) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "request body is required"})
		return
	}

	var req cookieAuthRequest
	if errUnmarshal := json.Unmarshal(rawBody, &req); errUnmarshal != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	if provider := strings.TrimSpace(req.Provider); provider != "" {
		if !strings.EqualFold(provider, "claude") && !strings.EqualFold(provider, "anthropic") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cookie auth is only supported for claude"})
			return
		}
	}

	sessionKey := strings.TrimSpace(req.SessionKey)
	codeAlias := strings.TrimSpace(req.Code)
	if sessionKey != "" && codeAlias != "" && sessionKey != codeAlias {
		c.JSON(http.StatusBadRequest, gin.H{"error": "conflicting session_key and code"})
		return
	}
	if sessionKey == "" {
		sessionKey = codeAlias
	}
	if sessionKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_key is required"})
		return
	}

	rawProxySnake := strings.TrimSpace(req.ProxyURL)
	rawProxyKebab := strings.TrimSpace(req.ProxyURLDash)
	if rawProxySnake != "" && rawProxyKebab != "" && rawProxySnake != rawProxyKebab {
		c.JSON(http.StatusBadRequest, gin.H{"error": "conflicting proxy_url values"})
		return
	}
	rawProxy := firstNonEmpty(rawProxySnake, rawProxyKebab)
	proxyURL, errProxy := validateOAuthSessionProxyURL(rawProxy)
	if errProxy != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid proxy_url"})
		return
	}

	isSetupToken := false
	if req.SetupToken != nil {
		isSetupToken = *req.SetupToken
	}
	switch strings.ToLower(strings.TrimSpace(req.Scope)) {
	case "":
	case "full":
		if req.SetupToken != nil && *req.SetupToken {
			c.JSON(http.StatusBadRequest, gin.H{"error": "conflicting setup_token and scope"})
			return
		}
		isSetupToken = false
	case "inference":
		if req.SetupToken != nil && !*req.SetupToken {
			c.JSON(http.StatusBadRequest, gin.H{"error": "conflicting setup_token and scope"})
			return
		}
		isSetupToken = true
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid scope: must be full or inference"})
		return
	}

	targetName := firstNonEmpty(strings.TrimSpace(req.Name), strings.TrimSpace(req.TargetAuthID), strings.TrimSpace(req.AuthID))
	targetAuthIndex := strings.TrimSpace(req.AuthIndex)
	verifyAfterLogin := req.Verify != nil && *req.Verify
	verifyModel := strings.TrimSpace(req.VerifyModel)

	var target oauthRecoveryTarget
	hasTarget := false
	if targetName != "" || targetAuthIndex != "" {
		targetAuth, okTarget := h.lookupAuthFile(targetName, targetAuthIndex)
		if !okTarget || targetAuth == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "auth file not found"})
			return
		}
		if !h.oauthTargetAuthMatches(targetAuth, "claude") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "provider does not match target credential"})
			return
		}
		targetEmail, targetAccountID := authIdentityEmailAndAccountID(targetAuth)
		targetOrgID := authIdentityOrganizationID(targetAuth)
		targetFileName := firstNonEmpty(strings.TrimSpace(targetAuth.FileName), targetAuth.ID)
		targetPath := strings.TrimSpace(targetAuth.Attributes[coreauth.AttributePath])
		target = oauthRecoveryTarget{
			AuthID:           targetAuth.ID,
			FileName:         targetFileName,
			Path:             targetPath,
			Provider:         "claude",
			Email:            targetEmail,
			AccountID:        targetAccountID,
			OrganizationID:   targetOrgID,
			VerifyAfterLogin: verifyAfterLogin,
			VerifyModel:      verifyModel,
		}
		hasTarget = true
	}

	ctx := PopulateAuthContext(c.Request.Context(), c)
	cfg := h.oauthConfigWithProxy(proxyURL)
	svc := newClaudeCookieOAuthService(cfg, proxyURL)

	bundle, resolvedScope, errAuth := svc.AuthorizeWithSessionKey(ctx, sessionKey, claude.CookieAuthOptions{
		SetupToken: isSetupToken,
	})
	if errAuth != nil {
		redacted := redactSessionProxyInString(errAuth.Error(), proxyURL)
		log.Warnf("Claude cookie auth failed: %s", redacted)
		status := clienterror.HTTPStatusFromErrorOr(errAuth, http.StatusBadGateway)
		if status < http.StatusBadRequest {
			status = http.StatusBadGateway
		}
		c.JSON(status, gin.H{"error": redacted})
		return
	}

	tokenStorage := svc.CreateTokenStorage(bundle)
	metadata := map[string]any{
		"email": tokenStorage.Email,
		"scope": resolvedScope,
	}
	if tokenStorage.AccountUUID != "" {
		metadata["account_uuid"] = tokenStorage.AccountUUID
	}
	if tokenStorage.OrganizationUUID != "" {
		metadata["organization_uuid"] = tokenStorage.OrganizationUUID
	}
	if tokenStorage.OrganizationName != "" {
		metadata["organization_name"] = tokenStorage.OrganizationName
	}
	if tokenStorage.OrganizationType != "" {
		metadata["organization_type"] = tokenStorage.OrganizationType
	}
	if tokenStorage.RateLimitTier != "" {
		metadata["rate_limit_tier"] = tokenStorage.RateLimitTier
	}
	if len(tokenStorage.DeviceIDs) > 0 {
		metadata[claude.ClaudeDeviceIDsMetadataKey] = append([]string(nil), tokenStorage.DeviceIDs...)
	}
	if isSetupToken {
		metadata["is_setup_token"] = true
	}

	fileName := claude.CredentialFileName(tokenStorage.Email, tokenStorage.OrganizationUUID, tokenStorage.AccountUUID)
	record := &coreauth.Auth{
		ID:       fileName,
		Provider: "claude",
		FileName: fileName,
		Storage:  tokenStorage,
		Metadata: metadata,
	}
	if hasTarget {
		if !applyOAuthRecoveryTargetToRecord(target, record) {
			c.JSON(http.StatusConflict, gin.H{"error": "authenticated account does not match target credential"})
			return
		}
		ctx = withTargetedOAuthSave(ctx)
	}
	applySessionProxyToAuthRecord(record, proxyURL)

	savedPath, errSave := h.saveTokenRecord(ctx, record)
	if errSave != nil {
		log.Errorf("Failed to save Claude cookie auth token: %v", errSave)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save authentication tokens"})
		return
	}

	resp := gin.H{
		"status":            "ok",
		"auth_id":           record.ID,
		"file_name":         record.FileName,
		"auth_file":         savedPath,
		"email":             tokenStorage.Email,
		"account_uuid":      tokenStorage.AccountUUID,
		"organization_uuid": tokenStorage.OrganizationUUID,
		"scope":             resolvedScope,
		"setup_token":       isSetupToken,
	}
	if verifyAfterLogin && h.authManager != nil {
		updated, errVerify := h.authManager.VerifyInference(c.Request.Context(), record.ID, verifyModel)
		if errVerify != nil {
			resp["verified"] = false
			resp["verify_error"] = coreauth.SanitizeRenewalMessage(errVerify.Error())
		} else {
			resp["verified"] = updated != nil && updated.InferenceVerified
		}
	}

	c.JSON(http.StatusOK, resp)
}
