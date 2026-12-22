package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/mailbox"
	"github.com/justrightnow/mingwenfly-go/internal/mailoauth"
)

func testIDToken(email string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	payload, _ := json.Marshal(map[string]any{"email": email, "preferred_username": email})
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

type fakeOAuthProvider struct {
	server  *httptest.Server
	mu      sync.Mutex
	forms   []url.Values
	revoked []string
	email   string
	// refreshAccessToken is returned for grant_type=refresh_token. When empty,
	// "access-refreshed" is used.
	refreshAccessToken string
	failRefresh        bool
}

func newFakeOAuthProvider(t *testing.T, email string) *fakeOAuthProvider {
	t.Helper()
	f := &fakeOAuthProvider{email: email}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/revoke" {
			if err := r.ParseForm(); err != nil {
				t.Errorf("parse revoke form: %v", err)
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			f.mu.Lock()
			f.revoked = append(f.revoked, r.Form.Get("token"))
			f.mu.Unlock()
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path != "/token" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse token form: %v", err)
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.forms = append(f.forms, r.Form)
		failRefresh := f.failRefresh
		refreshAccess := f.refreshAccessToken
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			if r.Form.Get("code") != "code-1" || r.Form.Get("client_id") != "google-client" ||
				r.Form.Get("client_secret") != "google-secret" || r.Form.Get("code_verifier") == "" {
				http.Error(w, `{"error":"invalid_grant","error_description":"bad authorization code"}`, http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "access-1", "refresh_token": "refresh-1", "expires_in": 3600,
				"scope": "openid email https://mail.google.com/", "token_type": "Bearer",
				"id_token": testIDToken(f.email),
			})
		case "refresh_token":
			if failRefresh {
				http.Error(w, `{"error":"invalid_grant","error_description":"refresh token revoked"}`, http.StatusBadRequest)
				return
			}
			if r.Form.Get("refresh_token") == "" {
				http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
				return
			}
			if refreshAccess == "" {
				refreshAccess = "access-refreshed"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": refreshAccess, "refresh_token": "refresh-2", "expires_in": 3600,
				"scope": "openid email https://mail.google.com/", "token_type": "Bearer",
			})
		default:
			http.Error(w, `{"error":"unsupported_grant_type"}`, http.StatusBadRequest)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeOAuthProvider) revokedTokens() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.revoked))
	copy(out, f.revoked)
	return out
}

func (f *fakeOAuthProvider) tokenForms() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]url.Values, len(f.forms))
	copy(out, f.forms)
	return out
}

func testOAuthConfig(providerURL, redirectURL string) mailoauth.Config {
	cfg := mailoauth.DefaultConfig("google-client", "google-secret", "microsoft-client", "microsoft-secret", redirectURL)
	for _, p := range []*mailoauth.ProviderConfig{&cfg.Gmail, &cfg.Outlook} {
		p.AuthURL = providerURL + "/auth"
		p.TokenURL = providerURL + "/token"
		p.UserInfoURL = providerURL + "/userinfo"
		p.RevokeURL = providerURL + "/revoke"
	}
	return cfg
}

func TestMailOAuthGmailFlowSyncAndRefresh(t *testing.T) {
	s, st := newTestServer(t)
	provider := newFakeOAuthProvider(t, "bills@example.com")
	redirect := "https://app.example.com/api/v1/mail/oauth/callback"
	s.WithMailKey([]byte("test-mail-key")).
		WithMailOAuthConfig(testOAuthConfig(provider.server.URL, redirect)).
		WithMailFetcher(&fakeMailFetcher{})

	startW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/oauth/gmail/start", "")
	if startW.Code != http.StatusOK {
		t.Fatalf("start oauth: %d %s", startW.Code, startW.Body.String())
	}
	var start struct {
		Provider string `json:"provider"`
		AuthURL  string `json:"auth_url"`
	}
	if err := json.Unmarshal(startW.Body.Bytes(), &start); err != nil {
		t.Fatal(err)
	}
	if start.Provider != "gmail" {
		t.Fatalf("provider = %q", start.Provider)
	}
	authURL, err := url.Parse(start.AuthURL)
	if err != nil {
		t.Fatal(err)
	}
	q := authURL.Query()
	state := q.Get("state")
	challenge := q.Get("code_challenge")
	if state == "" || q.Get("redirect_uri") != redirect || q.Get("client_id") != "google-client" ||
		!strings.Contains(q.Get("scope"), "https://mail.google.com/") ||
		challenge == "" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected auth url: %s", start.AuthURL)
	}

	callbackW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/callback?code=code-1&state="+url.QueryEscape(state), "")
	if callbackW.Code != http.StatusFound {
		t.Fatalf("callback: %d %s", callbackW.Code, callbackW.Body.String())
	}
	location := callbackW.Header().Get("Location")
	if !strings.HasPrefix(location, "/mail?") || !strings.Contains(location, "oauth=success") || !strings.Contains(location, "provider=gmail") {
		t.Fatalf("unexpected callback redirect: %q", location)
	}

	listW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/accounts", "")
	if listW.Code != http.StatusOK {
		t.Fatalf("list accounts: %d %s", listW.Code, listW.Body.String())
	}
	body := listW.Body.String()
	if strings.Contains(body, "access-1") || strings.Contains(body, "refresh-1") || strings.Contains(body, "oauth_refresh_cipher") {
		t.Fatalf("oauth token leaked in response: %s", body)
	}
	var accounts []struct {
		ID          string `json:"id"`
		Provider    string `json:"provider"`
		Email       string `json:"email"`
		IMAPHost    string `json:"imap_host"`
		IMAPPort    int    `json:"imap_port"`
		IMAPTLS     bool   `json:"imap_tls"`
		HasOAuth    bool   `json:"has_oauth"`
		HasPassword bool   `json:"has_password"`
	}
	if err := json.Unmarshal(listW.Body.Bytes(), &accounts); err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 {
		t.Fatalf("accounts = %d, want 1", len(accounts))
	}
	acct := accounts[0]
	if acct.Provider != "gmail" || acct.Email != "bills@example.com" || acct.IMAPHost != "imap.gmail.com" ||
		acct.IMAPPort != 993 || !acct.IMAPTLS || !acct.HasOAuth || acct.HasPassword {
		t.Fatalf("unexpected oauth account: %+v", acct)
	}
	stored, err := st.GetMailAccount(context.Background(), acct.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Provider != "gmail" || stored.OAuthRefreshCipher == "" || stored.OAuthAccessCipher == "" ||
		stored.OAuthExpiresAt == nil || stored.PasswordCipher != "" {
		t.Fatalf("oauth tokens not persisted correctly: %+v", stored)
	}
	cipher, _ := mailbox.NewCipher([]byte("test-mail-key"))
	if plain, err := cipher.Decrypt(stored.OAuthRefreshCipher); err != nil || plain != "refresh-1" {
		t.Fatalf("refresh token decrypt = %q, err = %v", plain, err)
	}
	if plain, err := cipher.Decrypt(stored.OAuthAccessCipher); err != nil || plain != "access-1" {
		t.Fatalf("access token decrypt = %q, err = %v", plain, err)
	}

	// A state value is one-time use.
	replayW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/callback?code=code-1&state="+url.QueryEscape(state), "")
	if replayW.Code != http.StatusFound || !strings.Contains(replayW.Header().Get("Location"), "oauth_error=") {
		t.Fatalf("replayed state should fail: %d %q", replayW.Code, replayW.Header().Get("Location"))
	}
	accountsW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/accounts", "")
	var accountsAfter []json.RawMessage
	_ = json.Unmarshal(accountsW.Body.Bytes(), &accountsAfter)
	if len(accountsAfter) != 1 {
		t.Fatalf("replay created duplicate accounts: %d", len(accountsAfter))
	}

	// Sync uses XOAUTH2 with the cached access token, without refreshing.
	fake := &fakeMailFetcher{result: mailbox.FetchResult{State: map[string]domain.MailFolderState{}}}
	_ = fake
	s.WithMailFetcher(fake)
	syncW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts/"+acct.ID+"/sync", "")
	if syncW.Code != http.StatusOK {
		t.Fatalf("sync oauth account: %d %s", syncW.Code, syncW.Body.String())
	}
	if fake.cfg.AuthType != "xoauth2" || fake.cfg.AccessToken != "access-1" || fake.cfg.Password != "" {
		t.Fatalf("unexpected oauth fetcher config: %+v", fake.cfg)
	}
	forms := provider.tokenForms()
	if len(forms) != 1 {
		t.Fatalf("unexpected token requests before refresh: %d", len(forms))
	}
	if verifier := forms[0].Get("code_verifier"); verifier == "" || mailoauth.CodeChallengeS256(verifier) != challenge {
		t.Fatalf("PKCE verifier mismatch: verifier=%q challenge=%q", verifier, challenge)
	}

	// Editing account settings must preserve OAuth tokens.
	updateW := request(t, s.Router(), http.MethodPut, "/api/v1/mail/accounts/"+acct.ID, `{"name":"我的 Gmail","since_days":60}`)
	if updateW.Code != http.StatusOK {
		t.Fatalf("update oauth account: %d %s", updateW.Code, updateW.Body.String())
	}
	updated, err := st.GetMailAccount(context.Background(), acct.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "我的 Gmail" || updated.OAuthRefreshCipher == "" || updated.Provider != "gmail" {
		t.Fatalf("update lost oauth fields: %+v", updated)
	}

	// Force an expired access token and verify refresh + persistence.
	updated.OAuthExpiresAt = ptrTime(time.Now().UTC().Add(-time.Hour))
	if err := st.UpdateMailAccount(context.Background(), updated); err != nil {
		t.Fatal(err)
	}
	fake2 := &fakeMailFetcher{result: mailbox.FetchResult{State: map[string]domain.MailFolderState{}}}
	s.WithMailFetcher(fake2)
	refreshSyncW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts/"+acct.ID+"/sync", "")
	if refreshSyncW.Code != http.StatusOK {
		t.Fatalf("sync after expiry: %d %s", refreshSyncW.Code, refreshSyncW.Body.String())
	}
	if fake2.cfg.AuthType != "xoauth2" || fake2.cfg.AccessToken != "access-refreshed" {
		t.Fatalf("fetcher did not receive refreshed token: %+v", fake2.cfg)
	}
	forms = provider.tokenForms()
	if len(forms) != 2 || forms[1].Get("grant_type") != "refresh_token" || forms[1].Get("refresh_token") != "refresh-1" {
		t.Fatalf("unexpected refresh request: %v", forms)
	}
	refreshedAccount, err := st.GetMailAccount(context.Background(), acct.ID)
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := cipher.Decrypt(refreshedAccount.OAuthRefreshCipher); err != nil || plain != "refresh-2" {
		t.Fatalf("new refresh token not persisted: %q %v", plain, err)
	}
	if plain, err := cipher.Decrypt(refreshedAccount.OAuthAccessCipher); err != nil || plain != "access-refreshed" {
		t.Fatalf("new access token not persisted: %q %v", plain, err)
	}
}

func TestMailOAuthCallbackBypassesAuthAndRejectsBadState(t *testing.T) {
	s, _ := newTestServer(t)
	provider := newFakeOAuthProvider(t, "secure@example.com")
	redirect := "https://app.example.com/api/v1/mail/oauth/callback"
	s.WithMailKey([]byte("test-mail-key")).
		WithMailOAuthConfig(testOAuthConfig(provider.server.URL, redirect)).
		WithBootstrapAuth("admin@example.com", "password123")

	// The start endpoint is protected.
	unauthStart := request(t, s.Router(), http.MethodPost, "/api/v1/mail/oauth/gmail/start", "")
	if unauthStart.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated start = %d, want 401", unauthStart.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/mail/oauth/gmail/start", nil)
	req.Header.Set("Authorization", "Bearer admin@example.com:password123")
	startW := httptest.NewRecorder()
	s.Router().ServeHTTP(startW, req)
	if startW.Code != http.StatusOK {
		t.Fatalf("authenticated start: %d %s", startW.Code, startW.Body.String())
	}
	var start struct {
		AuthURL string `json:"auth_url"`
	}
	_ = json.Unmarshal(startW.Body.Bytes(), &start)
	u, _ := url.Parse(start.AuthURL)
	state := u.Query().Get("state")

	// The browser callback has no Authorization header; state identifies the owner.
	callbackW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/callback?code=code-1&state="+url.QueryEscape(state), "")
	if callbackW.Code != http.StatusFound || !strings.Contains(callbackW.Header().Get("Location"), "oauth=success") {
		t.Fatalf("public callback failed: %d %s loc=%q", callbackW.Code, callbackW.Body.String(), callbackW.Header().Get("Location"))
	}

	badStateW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/callback?code=code-1&state=does-not-exist", "")
	if badStateW.Code != http.StatusFound || !strings.Contains(badStateW.Header().Get("Location"), "oauth_error=invalid_or_expired_state") {
		t.Fatalf("bad state callback: %d %q", badStateW.Code, badStateW.Header().Get("Location"))
	}

	providerErrW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/callback?error=access_denied&state=missing", "")
	if providerErrW.Code != http.StatusFound || !strings.Contains(providerErrW.Header().Get("Location"), "oauth_error=") {
		t.Fatalf("provider error callback: %d %q", providerErrW.Code, providerErrW.Header().Get("Location"))
	}
}

func TestMailOAuthUnconfiguredAndUnsupportedProviders(t *testing.T) {
	s, _ := newTestServer(t)
	s.WithMailKey([]byte("test-mail-key"))
	providersW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/providers", "")
	if providersW.Code != http.StatusOK {
		t.Fatalf("providers: %d %s", providersW.Code, providersW.Body.String())
	}
	var providers struct {
		RedirectURL string `json:"redirect_url"`
		Providers   map[string]struct {
			Label      string `json:"label"`
			Configured bool   `json:"configured"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(providersW.Body.Bytes(), &providers); err != nil {
		t.Fatal(err)
	}
	if providers.RedirectURL == "" || providers.Providers["gmail"].Configured || providers.Providers["outlook"].Configured {
		t.Fatalf("unexpected unconfigured providers: %+v", providers)
	}
	w := request(t, s.Router(), http.MethodPost, "/api/v1/mail/oauth/gmail/start", "")
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "GOOGLE_OAUTH_CLIENT_ID") {
		t.Fatalf("unconfigured start: %d %s", w.Code, w.Body.String())
	}
	w = request(t, s.Router(), http.MethodPost, "/api/v1/mail/oauth/yahoo/start", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unsupported provider start: %d %s", w.Code, w.Body.String())
	}
	cfg := mailoauth.DefaultConfig("g", "gs", "m", "ms", "https://app.example/cb")
	s.WithMailOAuthConfig(cfg)
	providersW = request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/providers", "")
	if !strings.Contains(providersW.Body.String(), `"configured":true`) {
		t.Fatalf("configured providers not reported: %s", providersW.Body.String())
	}
	w = request(t, s.Router(), http.MethodPost, "/api/v1/mail/oauth/outlook/start", "")
	if w.Code != http.StatusOK {
		t.Fatalf("outlook start: %d %s", w.Code, w.Body.String())
	}
	var start struct {
		AuthURL string `json:"auth_url"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &start)
	u, _ := url.Parse(start.AuthURL)
	if u.Host != "login.microsoftonline.com" || u.Query().Get("client_id") != "m" ||
		!strings.Contains(u.Query().Get("scope"), "IMAP.AccessAsUser.All") {
		t.Fatalf("unexpected outlook auth url: %s", start.AuthURL)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

func TestMailOAuthStateExpiryAndProviderDenied(t *testing.T) {
	s, st := newTestServer(t)
	provider := newFakeOAuthProvider(t, "denied@example.com")
	redirect := "https://app.example.com/api/v1/mail/oauth/callback"
	s.WithMailKey([]byte("test-mail-key")).
		WithMailOAuthConfig(testOAuthConfig(provider.server.URL, redirect))

	if err := st.CreateMailOAuthState(context.Background(), "expired-state", "gmail", redirect, "", time.Now().UTC().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	expiredW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/callback?code=code-1&state=expired-state", "")
	if expiredW.Code != http.StatusFound || !strings.Contains(expiredW.Header().Get("Location"), "oauth_error=invalid_or_expired_state") {
		t.Fatalf("expired state callback: %d %q", expiredW.Code, expiredW.Header().Get("Location"))
	}

	startW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/oauth/gmail/start", "")
	if startW.Code != http.StatusOK {
		t.Fatalf("start oauth: %d %s", startW.Code, startW.Body.String())
	}
	var start struct {
		AuthURL string `json:"auth_url"`
	}
	_ = json.Unmarshal(startW.Body.Bytes(), &start)
	u, _ := url.Parse(start.AuthURL)
	state := u.Query().Get("state")
	deniedW := request(t, s.Router(), http.MethodGet,
		"/api/v1/mail/oauth/callback?error=access_denied&error_description=user+denied&state="+url.QueryEscape(state), "")
	if deniedW.Code != http.StatusFound {
		t.Fatalf("provider denied callback: %d %s", deniedW.Code, deniedW.Body.String())
	}
	loc, _ := url.Parse(deniedW.Header().Get("Location"))
	if loc.Query().Get("oauth_error") != "user denied" || loc.Query().Get("provider") != "gmail" {
		t.Fatalf("unexpected denied redirect: %q", deniedW.Header().Get("Location"))
	}
	// The denied state was consumed and must not be reusable.
	replayW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/callback?code=code-1&state="+url.QueryEscape(state), "")
	if replayW.Code != http.StatusFound || !strings.Contains(replayW.Header().Get("Location"), "invalid_or_expired_state") {
		t.Fatalf("denied state should be consumed: %d %q", replayW.Code, replayW.Header().Get("Location"))
	}
}

func TestMailOAuthRefreshFailureMarksLastError(t *testing.T) {
	s, st := newTestServer(t)
	provider := newFakeOAuthProvider(t, "broken@example.com")
	provider.failRefresh = true
	redirect := "https://app.example.com/api/v1/mail/oauth/callback"
	s.WithMailKey([]byte("test-mail-key")).
		WithMailOAuthConfig(testOAuthConfig(provider.server.URL, redirect)).
		WithMailFetcher(&fakeMailFetcher{})

	cipher, _ := mailbox.NewCipher([]byte("test-mail-key"))
	accessCipher, _ := cipher.Encrypt("expired-access")
	refreshCipher, _ := cipher.Encrypt("refresh-1")
	expired := time.Now().UTC().Add(-time.Hour)
	account, err := st.CreateMailAccount(context.Background(), domain.MailAccount{
		Name: "Broken Gmail", Email: "broken@example.com", IMAPHost: "imap.gmail.com", IMAPPort: 993,
		IMAPTLS: true, Username: "broken@example.com", Provider: "gmail",
		OAuthAccessCipher: accessCipher, OAuthRefreshCipher: refreshCipher, OAuthExpiresAt: &expired,
		OAuthScope: "https://mail.google.com/", Folders: []string{"INBOX"}, SinceDays: 30, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	syncW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts/"+account.ID+"/sync", "")
	if syncW.Code != http.StatusBadGateway {
		t.Fatalf("refresh failure sync status = %d, body = %s", syncW.Code, syncW.Body.String())
	}
	stored, err := st.GetMailAccount(context.Background(), account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stored.LastError, "refresh token revoked") {
		t.Fatalf("last_error not updated on refresh failure: %q", stored.LastError)
	}
}

func TestMailOAuthDisconnectRevokesAndReauthorizes(t *testing.T) {
	s, st := newTestServer(t)
	provider := newFakeOAuthProvider(t, "disconnect@example.com")
	redirect := "https://app.example.com/api/v1/mail/oauth/callback"
	s.WithMailKey([]byte("test-mail-key")).
		WithMailOAuthConfig(testOAuthConfig(provider.server.URL, redirect)).
		WithMailFetcher(&fakeMailFetcher{})

	startW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/oauth/gmail/start", "")
	if startW.Code != http.StatusOK {
		t.Fatalf("start: %d %s", startW.Code, startW.Body.String())
	}
	var start struct {
		AuthURL string `json:"auth_url"`
	}
	_ = json.Unmarshal(startW.Body.Bytes(), &start)
	u, _ := url.Parse(start.AuthURL)
	state := u.Query().Get("state")
	callbackW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/callback?code=code-1&state="+url.QueryEscape(state), "")
	if callbackW.Code != http.StatusFound || !strings.Contains(callbackW.Header().Get("Location"), "oauth=success") {
		t.Fatalf("callback: %d %q", callbackW.Code, callbackW.Header().Get("Location"))
	}
	listW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/accounts", "")
	var accounts []struct {
		ID       string `json:"id"`
		Enabled  bool   `json:"enabled"`
		HasOAuth bool   `json:"has_oauth"`
	}
	if err := json.Unmarshal(listW.Body.Bytes(), &accounts); err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || !accounts[0].HasOAuth || !accounts[0].Enabled {
		t.Fatalf("unexpected account after callback: %+v", accounts)
	}
	accountID := accounts[0].ID

	disconnectW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts/"+accountID+"/oauth/disconnect", "")
	if disconnectW.Code != http.StatusOK {
		t.Fatalf("disconnect: %d %s", disconnectW.Code, disconnectW.Body.String())
	}
	var disconnect struct {
		AccountID     string `json:"account_id"`
		RemoteRevoked bool   `json:"remote_revoked"`
		Warning       string `json:"warning"`
	}
	if err := json.Unmarshal(disconnectW.Body.Bytes(), &disconnect); err != nil {
		t.Fatal(err)
	}
	if disconnect.AccountID != accountID || !disconnect.RemoteRevoked || disconnect.Warning != "" {
		t.Fatalf("unexpected disconnect result: %+v", disconnect)
	}
	if revoked := provider.revokedTokens(); len(revoked) != 1 || revoked[0] != "refresh-1" {
		t.Fatalf("provider revocation tokens = %v", revoked)
	}
	stored, err := st.GetMailAccount(context.Background(), accountID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.HasOAuth || stored.Enabled || stored.OAuthRefreshCipher != "" || stored.OAuthAccessCipher != "" ||
		stored.OAuthExpiresAt != nil || stored.LastError == "" {
		t.Fatalf("disconnect did not clear local OAuth state: %+v", stored)
	}
	syncW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts/"+accountID+"/sync", "")
	if syncW.Code != http.StatusBadGateway {
		t.Fatalf("sync after disconnect = %d, body = %s", syncW.Code, syncW.Body.String())
	}

	// Reauthorization updates the existing account and re-enables it.
	startW = request(t, s.Router(), http.MethodPost, "/api/v1/mail/oauth/gmail/start", "")
	_ = json.Unmarshal(startW.Body.Bytes(), &start)
	u, _ = url.Parse(start.AuthURL)
	state = u.Query().Get("state")
	callbackW = request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/callback?code=code-1&state="+url.QueryEscape(state), "")
	if callbackW.Code != http.StatusFound || !strings.Contains(callbackW.Header().Get("Location"), "oauth=success") {
		t.Fatalf("reauthorize callback: %d %q", callbackW.Code, callbackW.Header().Get("Location"))
	}
	reconnected, err := st.GetMailAccount(context.Background(), accountID)
	if err != nil {
		t.Fatal(err)
	}
	if !reconnected.HasOAuth || !reconnected.Enabled || reconnected.OAuthRefreshCipher == "" || reconnected.LastError != "" {
		t.Fatalf("reauthorization did not restore account: %+v", reconnected)
	}
	listW = request(t, s.Router(), http.MethodGet, "/api/v1/mail/accounts", "")
	var after []json.RawMessage
	_ = json.Unmarshal(listW.Body.Bytes(), &after)
	if len(after) != 1 {
		t.Fatalf("reauthorization created duplicate account: %d", len(after))
	}
}

func TestMailOAuthSaveConfigAndStart(t *testing.T) {
	s, st := newTestServer(t)
	s.WithMailKey([]byte("test-mail-key"))

	providersW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/oauth/providers", "")
	if providersW.Code != http.StatusOK || !strings.Contains(providersW.Body.String(), `"configured":false`) {
		t.Fatalf("initial providers: %d %s", providersW.Code, providersW.Body.String())
	}

	redirect := "https://app.example.com/api/v1/mail/oauth/callback"
	body, _ := json.Marshal(map[string]any{
		"provider": "gmail", "client_id": "saved-client", "client_secret": "saved-secret", "redirect_url": redirect,
	})
	saveW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/oauth/config", string(body))
	if saveW.Code != http.StatusOK {
		t.Fatalf("save config: %d %s", saveW.Code, saveW.Body.String())
	}
	if !strings.Contains(saveW.Body.String(), `"configured":true`) || !strings.Contains(saveW.Body.String(), redirect) {
		t.Fatalf("unexpected save response: %s", saveW.Body.String())
	}

	configs, err := st.ListMailOAuthConfigs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(configs) != 1 || configs[0].Provider != "gmail" || configs[0].ClientID != "saved-client" ||
		configs[0].ClientSecretCipher == "saved-secret" || strings.Contains(configs[0].ClientSecretCipher, "saved-secret") {
		t.Fatalf("stored oauth config = %+v", configs)
	}
	cipher, _ := mailbox.NewCipher([]byte("test-mail-key"))
	if secret, err := cipher.Decrypt(configs[0].ClientSecretCipher); err != nil || secret != "saved-secret" {
		t.Fatalf("decrypt stored secret = %q, %v", secret, err)
	}

	// A fresh server instance loads the saved config from the database.
	restarted := New(st).WithMailKey([]byte("test-mail-key"))
	startW := request(t, restarted.Router(), http.MethodPost, "/api/v1/mail/oauth/gmail/start", "")
	if startW.Code != http.StatusOK {
		t.Fatalf("start after restart: %d %s", startW.Code, startW.Body.String())
	}
	var start struct {
		AuthURL string `json:"auth_url"`
	}
	if err := json.Unmarshal(startW.Body.Bytes(), &start); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(start.AuthURL)
	if err != nil {
		t.Fatal(err)
	}
	if u.Query().Get("client_id") != "saved-client" || u.Query().Get("redirect_uri") != redirect ||
		u.Query().Get("code_challenge") == "" || u.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected auth url: %s", start.AuthURL)
	}

	badW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/oauth/config", `{"provider":"gmail","client_id":"","client_secret":""}`)
	if badW.Code != http.StatusBadRequest {
		t.Fatalf("missing credentials status = %d, body = %s", badW.Code, badW.Body.String())
	}
}
