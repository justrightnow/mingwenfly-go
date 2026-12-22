package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/justrightnow/mingwenfly-go/internal/auth"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/mailoauth"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

func isMailOAuthProvider(provider string) bool {
	switch mailoauth.NormalizeProvider(provider) {
	case mailoauth.ProviderGmail, mailoauth.ProviderOutlook:
		return true
	default:
		return false
	}
}

func mailOAuthProviderName(provider string) string {
	switch mailoauth.NormalizeProvider(provider) {
	case mailoauth.ProviderGmail:
		return "Gmail"
	case mailoauth.ProviderOutlook:
		return "Outlook"
	default:
		return "邮箱"
	}
}

func mailOAuthConfigHint(provider string) string {
	switch mailoauth.NormalizeProvider(provider) {
	case mailoauth.ProviderGmail:
		return "Gmail OAuth 未配置：请设置 GOOGLE_OAUTH_CLIENT_ID 和 GOOGLE_OAUTH_CLIENT_SECRET"
	case mailoauth.ProviderOutlook:
		return "Outlook OAuth 未配置：请设置 MICROSOFT_OAUTH_CLIENT_ID 和 MICROSOFT_OAUTH_CLIENT_SECRET"
	default:
		return "不支持的 OAuth 邮箱服务"
	}
}

type mailOAuthConfigRequest struct {
	Provider     string `json:"provider"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	RedirectURL  string `json:"redirect_url"`
}

// applyStoredMailOAuthConfig overlays credentials saved through the API on top
// of the startup environment configuration.
func (s *Server) applyStoredMailOAuthConfig(ctx context.Context) {
	if s.mailOAuth == nil || s.store == nil {
		return
	}
	configs, err := s.store.ListMailOAuthConfigs(ctx)
	if err != nil || len(configs) == 0 {
		return
	}
	cipher, err := s.mailCipher()
	if err != nil {
		return
	}
	for _, cfg := range configs {
		secret, err := cipher.Decrypt(cfg.ClientSecretCipher)
		if err != nil {
			continue
		}
		s.mailOAuth.UpdateProviderCredentials(cfg.Provider, cfg.ClientID, secret, cfg.RedirectURL)
	}
}

func (s *Server) mailOAuthProvidersPayload(r *http.Request) map[string]any {
	gmailConfigured := s.mailOAuth != nil && s.mailOAuth.Configured(mailoauth.ProviderGmail)
	outlookConfigured := s.mailOAuth != nil && s.mailOAuth.Configured(mailoauth.ProviderOutlook)
	return map[string]any{
		"redirect_url": s.mailOAuthRedirectURI(r),
		"providers": map[string]any{
			mailoauth.ProviderGmail:   map[string]any{"label": "Gmail", "configured": gmailConfigured},
			mailoauth.ProviderOutlook: map[string]any{"label": "Outlook", "configured": outlookConfigured},
		},
	}
}

func (s *Server) saveMailOAuthConfig(w http.ResponseWriter, r *http.Request) {
	var in mailOAuthConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("无效的 OAuth 配置"))
		return
	}
	provider := mailoauth.NormalizeProvider(in.Provider)
	if !isMailOAuthProvider(provider) {
		writeErr(w, http.StatusBadRequest, errors.New("不支持的 OAuth 邮箱服务，仅支持 gmail 和 outlook"))
		return
	}
	clientID := strings.TrimSpace(in.ClientID)
	clientSecret := strings.TrimSpace(in.ClientSecret)
	if clientID == "" || clientSecret == "" {
		writeErr(w, http.StatusBadRequest, errors.New("Client ID 和 Client Secret 均为必填"))
		return
	}
	cipher, err := s.mailCipher()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	secretCipher, err := cipher.Encrypt(clientSecret)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	redirectURL := strings.TrimSpace(in.RedirectURL)
	if err := s.store.SaveMailOAuthConfig(r.Context(), provider, clientID, secretCipher, redirectURL); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if s.mailOAuth != nil {
		s.mailOAuth.UpdateProviderCredentials(provider, clientID, clientSecret, redirectURL)
	}
	s.audit(r, "mail.oauth_config_saved", "mail_oauth_config", provider, provider)
	writeJSON(w, http.StatusOK, s.mailOAuthProvidersPayload(r))
}

func (s *Server) startMailOAuth(w http.ResponseWriter, r *http.Request) {
	s.applyStoredMailOAuthConfig(r.Context())
	provider := mailoauth.NormalizeProvider(chi.URLParam(r, "provider"))
	if !isMailOAuthProvider(provider) {
		writeErr(w, http.StatusBadRequest, errors.New("不支持的 OAuth 邮箱服务，仅支持 gmail 和 outlook"))
		return
	}
	if s.mailOAuth == nil || !s.mailOAuth.Configured(provider) {
		writeErr(w, http.StatusBadRequest, errors.New(mailOAuthConfigHint(provider)))
		return
	}
	cipher, err := s.mailCipher()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	state, err := auth.NewToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	verifier, err := mailoauth.NewCodeVerifier()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	verifierCipher, err := cipher.Encrypt(verifier)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	redirectURI := s.mailOAuthRedirectURI(r)
	authURL, err := s.mailOAuth.AuthURL(provider, state, redirectURI, mailoauth.CodeChallengeS256(verifier))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	expiresAt := time.Now().UTC().Add(10 * time.Minute)
	if err := s.store.CreateMailOAuthState(r.Context(), state, provider, redirectURI, verifierCipher, expiresAt); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"provider": provider,
		"auth_url": authURL,
	})
}

func (s *Server) mailOAuthRedirectURI(r *http.Request) string {
	if s.mailOAuth != nil {
		if configured := s.mailOAuth.RedirectURL(); configured != "" {
			return configured
		}
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		scheme = "https"
	}
	host := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = strings.TrimSpace(r.Host)
	}
	return scheme + "://" + host + "/api/v1/mail/oauth/callback"
}

func (s *Server) mailOAuthFrontendTarget(params url.Values) string {
	base := strings.TrimRight(strings.TrimSpace(s.mailOAuthFrontendURL), "/")
	target := base + "/mail"
	if encoded := params.Encode(); encoded != "" {
		target += "?" + encoded
	}
	return target
}

func truncateOAuthMessage(msg string) string {
	msg = strings.TrimSpace(msg)
	if len(msg) > 500 {
		return msg[:500]
	}
	return msg
}

func (s *Server) redirectMailOAuthError(w http.ResponseWriter, r *http.Request, provider, message string) {
	params := url.Values{}
	params.Set("oauth_error", truncateOAuthMessage(message))
	if provider != "" {
		params.Set("provider", mailoauth.NormalizeProvider(provider))
	}
	http.Redirect(w, r, s.mailOAuthFrontendTarget(params), http.StatusFound)
}

func (s *Server) redirectMailOAuthSuccess(w http.ResponseWriter, r *http.Request, provider, accountID string) {
	params := url.Values{}
	params.Set("oauth", "success")
	params.Set("provider", mailoauth.NormalizeProvider(provider))
	if accountID != "" {
		params.Set("account", accountID)
	}
	http.Redirect(w, r, s.mailOAuthFrontendTarget(params), http.StatusFound)
}

func (s *Server) mailOAuthCallback(w http.ResponseWriter, r *http.Request) {
	s.applyStoredMailOAuthConfig(r.Context())
	query := r.URL.Query()
	state := strings.TrimSpace(query.Get("state"))
	if state == "" {
		s.redirectMailOAuthError(w, r, "", "missing_state")
		return
	}
	st, err := s.store.ConsumeMailOAuthState(r.Context(), state)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.redirectMailOAuthError(w, r, "", "invalid_or_expired_state")
		} else {
			s.redirectMailOAuthError(w, r, "", "state_lookup_failed")
		}
		return
	}
	if providerErr := strings.TrimSpace(query.Get("error")); providerErr != "" {
		msg := strings.TrimSpace(query.Get("error_description"))
		if msg == "" {
			msg = providerErr
		}
		s.redirectMailOAuthError(w, r, st.Provider, msg)
		return
	}
	code := strings.TrimSpace(query.Get("code"))
	if code == "" {
		s.redirectMailOAuthError(w, r, st.Provider, "missing_code")
		return
	}
	ctx := store.WithOwner(r.Context(), st.OwnerID)
	if s.mailOAuth == nil || !s.mailOAuth.Configured(st.Provider) {
		s.redirectMailOAuthError(w, r, st.Provider, mailOAuthConfigHint(st.Provider))
		return
	}
	cipher, err := s.mailCipher()
	if err != nil {
		s.redirectMailOAuthError(w, r, st.Provider, err.Error())
		return
	}
	codeVerifier := ""
	if st.CodeVerifierCipher != "" {
		codeVerifier, err = cipher.Decrypt(st.CodeVerifierCipher)
		if err != nil {
			s.redirectMailOAuthError(w, r, st.Provider, "OAuth state 校验失败，请重新授权")
			return
		}
	}
	token, err := s.mailOAuth.Exchange(ctx, st.Provider, code, st.RedirectURI, codeVerifier)
	if err != nil {
		s.redirectMailOAuthError(w, r, st.Provider, err.Error())
		return
	}
	email, err := s.mailOAuth.UserEmail(ctx, st.Provider, token)
	if err != nil {
		s.redirectMailOAuthError(w, r, st.Provider, err.Error())
		return
	}
	email = strings.TrimSpace(email)
	if email == "" || !strings.Contains(email, "@") {
		s.redirectMailOAuthError(w, r, st.Provider, "OAuth 未返回有效的邮箱地址")
		return
	}
	existing, err := s.store.GetMailAccountByProviderEmail(ctx, st.Provider, email)
	hasExisting := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.redirectMailOAuthError(w, r, st.Provider, "读取邮箱账号失败")
		return
	}
	var refreshCipher string
	if strings.TrimSpace(token.RefreshToken) != "" {
		refreshCipher, err = cipher.Encrypt(token.RefreshToken)
		if err != nil {
			s.redirectMailOAuthError(w, r, st.Provider, "加密 OAuth 令牌失败")
			return
		}
	} else if hasExisting && existing.OAuthRefreshCipher != "" {
		refreshCipher = existing.OAuthRefreshCipher
	} else {
		s.redirectMailOAuthError(w, r, st.Provider, "OAuth 未返回 refresh_token，请重新授权并允许离线访问")
		return
	}
	accessCipher, err := cipher.Encrypt(token.AccessToken)
	if err != nil {
		s.redirectMailOAuthError(w, r, st.Provider, "加密 OAuth 令牌失败")
		return
	}
	expiresAt := token.ExpiresAt(time.Now().UTC())
	providerCfg, _ := s.mailOAuth.Provider(st.Provider)
	var account domain.MailAccount
	if hasExisting {
		wasConnected := existing.HasOAuth
		account = existing
		account.Provider = st.Provider
		account.OAuthRefreshCipher = refreshCipher
		account.OAuthAccessCipher = accessCipher
		account.OAuthExpiresAt = &expiresAt
		account.OAuthScope = token.Scope
		account.HasOAuth = true
		account.LastError = ""
		if !wasConnected {
			account.Enabled = true
		}
		if strings.TrimSpace(account.IMAPHost) == "" {
			account.IMAPHost = providerCfg.IMAPHost
		}
		if account.IMAPPort <= 0 {
			account.IMAPPort = providerCfg.IMAPPort
		}
		if account.IMAPPort <= 0 {
			account.IMAPPort = 993
		}
		if strings.TrimSpace(account.Username) == "" {
			account.Username = email
		}
		if len(account.Folders) == 0 {
			account.Folders = []string{"INBOX"}
		}
		if err := s.store.UpdateMailAccount(ctx, account); err != nil {
			s.redirectMailOAuthError(w, r, st.Provider, "保存邮箱授权失败")
			return
		}
	} else {
		port := providerCfg.IMAPPort
		if port <= 0 {
			port = 993
		}
		account = domain.MailAccount{
			Name:               email,
			Email:              email,
			IMAPHost:           providerCfg.IMAPHost,
			IMAPPort:           port,
			IMAPTLS:            true,
			Username:           email,
			Provider:           st.Provider,
			OAuthRefreshCipher: refreshCipher,
			OAuthAccessCipher:  accessCipher,
			OAuthExpiresAt:     &expiresAt,
			OAuthScope:         token.Scope,
			HasOAuth:           true,
			Folders:            []string{"INBOX"},
			SinceDays:          30,
			Enabled:            true,
		}
		account, err = s.store.CreateMailAccount(ctx, account)
		if err != nil {
			s.redirectMailOAuthError(w, r, st.Provider, "保存邮箱授权失败")
			return
		}
	}
	_ = s.store.CreateAuditEntry(ctx, "", "mail.oauth_connected", "mail_account", account.ID, st.Provider+" "+email)
	s.redirectMailOAuthSuccess(w, r, st.Provider, account.ID)
}

func (s *Server) mailOAuthProviders(w http.ResponseWriter, r *http.Request) {
	s.applyStoredMailOAuthConfig(r.Context())
	writeJSON(w, http.StatusOK, s.mailOAuthProvidersPayload(r))
}

type mailOAuthDisconnectResult struct {
	AccountID     string `json:"account_id"`
	RemoteRevoked bool   `json:"remote_revoked"`
	Warning       string `json:"warning,omitempty"`
}

func (s *Server) disconnectMailOAuth(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	account, err := s.store.GetMailAccount(ctx, chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("mail account not found"))
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	if !isMailOAuthProvider(account.Provider) {
		writeErr(w, http.StatusBadRequest, errors.New("该邮箱不是 OAuth 授权账号"))
		return
	}
	cipher, err := s.mailCipher()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	result := mailOAuthDisconnectResult{AccountID: account.ID}
	if account.OAuthRefreshCipher != "" && s.mailOAuth != nil {
		refresh, err := cipher.Decrypt(account.OAuthRefreshCipher)
		if err != nil {
			result.Warning = "无法解密 refresh token，已仅清除本地授权"
		} else if strings.TrimSpace(refresh) != "" {
			if p, ok := s.mailOAuth.Provider(account.Provider); ok && strings.TrimSpace(p.RevokeURL) != "" {
				if err := s.mailOAuth.Revoke(ctx, account.Provider, refresh); err != nil {
					result.Warning = err.Error()
				} else {
					result.RemoteRevoked = true
				}
			}
		}
	}
	account.OAuthRefreshCipher = ""
	account.OAuthAccessCipher = ""
	account.OAuthExpiresAt = nil
	account.OAuthScope = ""
	account.HasOAuth = false
	account.Enabled = false
	account.LastError = "OAuth 授权已断开，请重新授权"
	if err := s.store.UpdateMailAccount(ctx, account); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "mail.oauth_disconnected", "mail_account", account.ID, account.Provider)
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) mailOAuthAccessToken(ctx context.Context, account *domain.MailAccount) (string, error) {
	s.applyStoredMailOAuthConfig(ctx)
	if s.mailOAuth == nil || !isMailOAuthProvider(account.Provider) {
		return "", errors.New("OAuth 邮箱客户端未初始化")
	}
	cipher, err := s.mailCipher()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	if account.OAuthAccessCipher != "" && account.OAuthExpiresAt != nil &&
		now.Before(account.OAuthExpiresAt.Add(-time.Minute)) {
		if access, err := cipher.Decrypt(account.OAuthAccessCipher); err == nil && strings.TrimSpace(access) != "" {
			return access, nil
		}
	}
	refresh, err := cipher.Decrypt(account.OAuthRefreshCipher)
	if err != nil || strings.TrimSpace(refresh) == "" {
		return "", errors.New("OAuth 授权已失效，请重新授权该邮箱")
	}
	token, err := s.mailOAuth.Refresh(ctx, account.Provider, refresh)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(token.RefreshToken) == "" {
		token.RefreshToken = refresh
	}
	accessCipher, err := cipher.Encrypt(token.AccessToken)
	if err != nil {
		return "", err
	}
	refreshCipher, err := cipher.Encrypt(token.RefreshToken)
	if err != nil {
		return "", err
	}
	expiresAt := token.ExpiresAt(now)
	scope := token.Scope
	if scope == "" {
		scope = account.OAuthScope
	}
	if err := s.store.UpdateMailAccountOAuth(ctx, account.ID, accessCipher, refreshCipher, &expiresAt, scope); err != nil {
		return "", fmt.Errorf("保存刷新后的 OAuth 令牌失败: %w", err)
	}
	account.OAuthAccessCipher = accessCipher
	account.OAuthRefreshCipher = refreshCipher
	account.OAuthExpiresAt = &expiresAt
	account.OAuthScope = scope
	return token.AccessToken, nil
}
