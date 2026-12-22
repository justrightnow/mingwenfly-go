// Package mailoauth implements the OAuth2 authorization-code flow used to
// connect Gmail and Outlook IMAP mailboxes with XOAUTH2.
package mailoauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ProviderGmail   = "gmail"
	ProviderOutlook = "outlook"
)

// ProviderConfig describes one OAuth identity provider and its IMAP defaults.
type ProviderConfig struct {
	Name         string
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
	RevokeURL    string
	UserInfoURL  string
	Scopes       []string
	IMAPHost     string
	IMAPPort     int
	AuthParams   url.Values
}

// Config holds provider client credentials and the shared callback URL.
type Config struct {
	RedirectURL string
	Gmail       ProviderConfig
	Outlook     ProviderConfig
	HTTPClient  *http.Client
}

// DefaultConfig returns the production Gmail and Microsoft OAuth endpoints.
func DefaultConfig(googleClientID, googleClientSecret, microsoftClientID, microsoftClientSecret, redirectURL string) Config {
	return Config{
		RedirectURL: redirectURL,
		Gmail: ProviderConfig{
			Name:         "Gmail",
			ClientID:     googleClientID,
			ClientSecret: googleClientSecret,
			AuthURL:      "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL:     "https://oauth2.googleapis.com/token",
			RevokeURL:    "https://oauth2.googleapis.com/revoke",
			UserInfoURL:  "https://openidconnect.googleapis.com/v1/userinfo",
			Scopes:       []string{"openid", "email", "https://mail.google.com/"},
			IMAPHost:     "imap.gmail.com",
			IMAPPort:     993,
			AuthParams: url.Values{
				"access_type": {"offline"},
				"prompt":      {"consent"},
			},
		},
		Outlook: ProviderConfig{
			Name:         "Outlook",
			ClientID:     microsoftClientID,
			ClientSecret: microsoftClientSecret,
			AuthURL:      "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
			TokenURL:     "https://login.microsoftonline.com/common/oauth2/v2.0/token",
			UserInfoURL:  "https://graph.microsoft.com/v1.0/me?$select=mail,userPrincipalName",
			Scopes:       []string{"openid", "email", "profile", "offline_access", "User.Read", "https://outlook.office.com/IMAP.AccessAsUser.All"},
			IMAPHost:     "outlook.office365.com",
			IMAPPort:     993,
			AuthParams: url.Values{
				"prompt": {"select_account"},
			},
		},
	}
}

// Client performs OAuth token exchanges and refreshes.
type Client struct {
	mu         sync.RWMutex
	cfg        Config
	httpClient *http.Client
}

// New creates a Client. An HTTP client with a 20 second timeout is used unless
// Config.HTTPClient is supplied (useful for tests).
func New(cfg Config) *Client {
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{cfg: cfg, httpClient: hc}
}

// RedirectURL returns the configured shared OAuth callback URL, if any.
func (c *Client) RedirectURL() string {
	if c == nil {
		return ""
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return strings.TrimSpace(c.cfg.RedirectURL)
}

// NormalizeProvider normalizes a provider slug.
func NormalizeProvider(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// Provider returns the configuration for a supported provider.
func (c *Client) Provider(name string) (ProviderConfig, bool) {
	if c == nil {
		return ProviderConfig{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	switch NormalizeProvider(name) {
	case ProviderGmail:
		return c.cfg.Gmail, true
	case ProviderOutlook:
		return c.cfg.Outlook, true
	default:
		return ProviderConfig{}, false
	}
}

// UpdateProviderCredentials updates a provider's client credentials and the
// shared callback URL without rebuilding the client. Empty redirectURL keeps
// the current callback setting.
func (c *Client) UpdateProviderCredentials(name, clientID, clientSecret, redirectURL string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if strings.TrimSpace(redirectURL) != "" {
		c.cfg.RedirectURL = strings.TrimSpace(redirectURL)
	}
	switch NormalizeProvider(name) {
	case ProviderGmail:
		c.cfg.Gmail.ClientID = strings.TrimSpace(clientID)
		c.cfg.Gmail.ClientSecret = strings.TrimSpace(clientSecret)
		return true
	case ProviderOutlook:
		c.cfg.Outlook.ClientID = strings.TrimSpace(clientID)
		c.cfg.Outlook.ClientSecret = strings.TrimSpace(clientSecret)
		return true
	default:
		return false
	}
}

// Configured reports whether the provider has client credentials and endpoints.
func (c *Client) Configured(name string) bool {
	p, ok := c.Provider(name)
	if !ok {
		return false
	}
	return strings.TrimSpace(p.ClientID) != "" && strings.TrimSpace(p.ClientSecret) != "" &&
		strings.TrimSpace(p.AuthURL) != "" && strings.TrimSpace(p.TokenURL) != ""
}

// NewCodeVerifier returns a random RFC 7636 PKCE code verifier.
func NewCodeVerifier() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// CodeChallengeS256 derives the S256 PKCE challenge for a verifier.
func CodeChallengeS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// AuthURL builds the authorization URL for provider with a one-time state,
// redirect URI and optional PKCE S256 challenge.
func (c *Client) AuthURL(provider, state, redirectURI, codeChallenge string) (string, error) {
	p, ok := c.Provider(provider)
	if !ok {
		return "", fmt.Errorf("unsupported OAuth provider %q", provider)
	}
	if !c.Configured(provider) {
		return "", fmt.Errorf("%s OAuth 未配置客户端凭据", p.Name)
	}
	if strings.TrimSpace(state) == "" {
		return "", errors.New("OAuth state is required")
	}
	if strings.TrimSpace(redirectURI) == "" {
		return "", errors.New("OAuth redirect URI is required")
	}
	u, err := url.Parse(p.AuthURL)
	if err != nil {
		return "", fmt.Errorf("invalid %s auth URL: %w", p.Name, err)
	}
	q := u.Query()
	q.Set("client_id", p.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", strings.Join(p.Scopes, " "))
	q.Set("state", state)
	if codeChallenge != "" {
		q.Set("code_challenge", codeChallenge)
		q.Set("code_challenge_method", "S256")
	}
	for key, values := range p.AuthParams {
		q.Del(key)
		for _, value := range values {
			q.Add(key, value)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Revoke asks the provider to revoke a refresh token. Providers without a
// revocation endpoint are a no-op; callers can still discard local tokens.
func (c *Client) Revoke(ctx context.Context, provider, token string) error {
	p, ok := c.Provider(provider)
	if !ok {
		return fmt.Errorf("unsupported OAuth provider %q", provider)
	}
	if strings.TrimSpace(p.RevokeURL) == "" {
		return nil
	}
	if strings.TrimSpace(token) == "" {
		return nil
	}
	form := url.Values{}
	form.Set("token", token)
	form.Set("token_type_hint", "refresh_token")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.RevokeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s OAuth 撤销请求失败: %w", p.Name, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var oerr oauthErrorResponse
		_ = json.Unmarshal(body, &oerr)
		msg := strings.TrimSpace(oerr.ErrorDescription)
		if msg == "" {
			msg = strings.TrimSpace(oerr.Error)
		}
		if msg == "" {
			msg = resp.Status
		}
		return fmt.Errorf("%s OAuth 撤销被拒绝: %s", p.Name, msg)
	}
	return nil
}

// Token is an OAuth token response.
type Token struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	TokenType    string `json:"token_type"`
	IDToken      string `json:"id_token"`
}

// ExpiresAt returns the absolute access-token expiry. Providers that omit
// expires_in get a conservative one-hour lifetime.
func (t Token) ExpiresAt(now time.Time) time.Time {
	lifetime := t.ExpiresIn
	if lifetime <= 0 {
		lifetime = 3600
	}
	return now.Add(time.Duration(lifetime) * time.Second)
}

// Exchange swaps an authorization code for tokens. When codeVerifier is set it
// is sent as the PKCE code_verifier matching the authorization challenge.
func (c *Client) Exchange(ctx context.Context, provider, code, redirectURI, codeVerifier string) (Token, error) {
	p, ok := c.Provider(provider)
	if !ok {
		return Token{}, fmt.Errorf("unsupported OAuth provider %q", provider)
	}
	if !c.Configured(provider) {
		return Token{}, fmt.Errorf("%s OAuth 未配置客户端凭据", p.Name)
	}
	if strings.TrimSpace(code) == "" {
		return Token{}, errors.New("authorization code is required")
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret)
	if codeVerifier != "" {
		form.Set("code_verifier", codeVerifier)
	}
	return c.tokenRequest(ctx, p, form)
}

// Refresh obtains a new access token using a refresh token.
func (c *Client) Refresh(ctx context.Context, provider, refreshToken string) (Token, error) {
	p, ok := c.Provider(provider)
	if !ok {
		return Token{}, fmt.Errorf("unsupported OAuth provider %q", provider)
	}
	if !c.Configured(provider) {
		return Token{}, fmt.Errorf("%s OAuth 未配置客户端凭据", p.Name)
	}
	if strings.TrimSpace(refreshToken) == "" {
		return Token{}, errors.New("refresh token is required")
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret)
	return c.tokenRequest(ctx, p, form)
}

type tokenResponse struct {
	AccessToken  string          `json:"access_token"`
	RefreshToken string          `json:"refresh_token"`
	ExpiresIn    json.RawMessage `json:"expires_in"`
	Scope        string          `json:"scope"`
	TokenType    string          `json:"token_type"`
	IDToken      string          `json:"id_token"`
}

type oauthErrorResponse struct {
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
	ErrorURI         string `json:"error_uri"`
}

func (c *Client) tokenRequest(ctx context.Context, p ProviderConfig, form url.Values) (Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Token{}, fmt.Errorf("%s OAuth 令牌请求失败: %w", p.Name, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Token{}, fmt.Errorf("读取 %s OAuth 响应失败: %w", p.Name, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var oerr oauthErrorResponse
		_ = json.Unmarshal(body, &oerr)
		msg := strings.TrimSpace(oerr.ErrorDescription)
		if msg == "" {
			msg = strings.TrimSpace(oerr.Error)
		}
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		if msg == "" {
			msg = resp.Status
		}
		return Token{}, fmt.Errorf("%s OAuth 令牌请求被拒绝: %s", p.Name, msg)
	}
	var parsed tokenResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return Token{}, fmt.Errorf("解析 %s OAuth 响应失败: %w", p.Name, err)
	}
	if strings.TrimSpace(parsed.AccessToken) == "" {
		return Token{}, fmt.Errorf("%s OAuth 响应缺少 access_token", p.Name)
	}
	return Token{
		AccessToken:  parsed.AccessToken,
		RefreshToken: parsed.RefreshToken,
		ExpiresIn:    parseExpiresIn(parsed.ExpiresIn),
		Scope:        parsed.Scope,
		TokenType:    parsed.TokenType,
		IDToken:      parsed.IDToken,
	}, nil
}

func parseExpiresIn(raw json.RawMessage) int64 {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return 0
	}
	text = strings.Trim(text, `"`)
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// UserEmail resolves the mailbox email from the ID token or provider userinfo
// endpoint.
func (c *Client) UserEmail(ctx context.Context, provider string, token Token) (string, error) {
	if email := EmailFromIDToken(token.IDToken); email != "" {
		return email, nil
	}
	p, ok := c.Provider(provider)
	if !ok {
		return "", fmt.Errorf("unsupported OAuth provider %q", provider)
	}
	if strings.TrimSpace(p.UserInfoURL) == "" {
		return "", fmt.Errorf("%s OAuth 响应缺少可识别的邮箱地址", p.Name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.UserInfoURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("获取 %s 用户信息失败: %w", p.Name, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("读取 %s 用户信息失败: %w", p.Name, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("获取 %s 用户信息被拒绝: %s", p.Name, resp.Status)
	}
	var info struct {
		Email             string `json:"email"`
		Mail              string `json:"mail"`
		UserPrincipalName string `json:"userPrincipalName"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return "", fmt.Errorf("解析 %s 用户信息失败: %w", p.Name, err)
	}
	for _, candidate := range []string{info.Email, info.Mail, info.UserPrincipalName, info.PreferredUsername} {
		if candidate = strings.TrimSpace(candidate); candidate != "" && strings.Contains(candidate, "@") {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%s 用户信息中没有邮箱地址", p.Name)
}

// EmailFromIDToken extracts an email claim from an OIDC ID token. The token is
// received directly from the provider's TLS token endpoint, so callers can rely
// on its claims without a separate signature check for this mailbox identity
// use case.
func EmailFromIDToken(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Email             string `json:"email"`
		PreferredUsername string `json:"preferred_username"`
		UPN               string `json:"upn"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	for _, candidate := range []string{claims.Email, claims.PreferredUsername, claims.UPN} {
		if candidate = strings.TrimSpace(candidate); candidate != "" && strings.Contains(candidate, "@") {
			return candidate
		}
	}
	return ""
}
