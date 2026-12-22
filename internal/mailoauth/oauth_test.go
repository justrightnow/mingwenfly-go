package mailoauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func fakeIDToken(email string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	payload, _ := json.Marshal(map[string]any{"email": email, "preferred_username": email})
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

func TestAuthURLIncludesOAuthParameters(t *testing.T) {
	cfg := DefaultConfig("google-id", "google-secret", "ms-id", "ms-secret", "https://app.example/api/v1/mail/oauth/callback")
	c := New(cfg)
	verifier, err := NewCodeVerifier()
	if err != nil {
		t.Fatal(err)
	}
	challenge := CodeChallengeS256(verifier)
	raw, err := c.AuthURL(ProviderGmail, "state-123", cfg.RedirectURL, challenge)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Host != "accounts.google.com" || q.Get("client_id") != "google-id" ||
		q.Get("redirect_uri") != cfg.RedirectURL || q.Get("response_type") != "code" ||
		q.Get("state") != "state-123" || q.Get("access_type") != "offline" || q.Get("prompt") != "consent" ||
		q.Get("code_challenge") != challenge || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected auth url: %s", raw)
	}
	if !strings.Contains(q.Get("scope"), "https://mail.google.com/") {
		t.Fatalf("missing gmail scope: %q", q.Get("scope"))
	}
	outlook, err := c.AuthURL(ProviderOutlook, "state-456", cfg.RedirectURL, "")
	if err != nil {
		t.Fatal(err)
	}
	ou, _ := url.Parse(outlook)
	oq := ou.Query()
	if ou.Host != "login.microsoftonline.com" || oq.Get("client_id") != "ms-id" ||
		!strings.Contains(oq.Get("scope"), "offline_access") ||
		!strings.Contains(oq.Get("scope"), "https://outlook.office.com/IMAP.AccessAsUser.All") {
		t.Fatalf("unexpected outlook auth url: %s", outlook)
	}
}

func TestExchangeRefreshAndUserEmail(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		switch r.URL.Path {
		case "/token":
			calls = append(calls, r.Form.Get("grant_type"))
			if r.Form.Get("client_id") != "client-id" || r.Form.Get("client_secret") != "client-secret" {
				t.Errorf("bad client credentials: %v", r.Form)
			}
			w.Header().Set("Content-Type", "application/json")
			if r.Form.Get("grant_type") == "authorization_code" {
				if r.Form.Get("code") != "code-1" || r.Form.Get("redirect_uri") != "https://app.example/cb" ||
					r.Form.Get("code_verifier") != "verifier-1" {
					t.Errorf("bad code exchange form: %v", r.Form)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token": "access-1", "refresh_token": "refresh-1",
					"expires_in": 3600, "scope": "openid email", "token_type": "Bearer",
					"id_token": fakeIDToken("bills@example.com"),
				})
				return
			}
			if r.Form.Get("grant_type") == "refresh_token" {
				if r.Form.Get("refresh_token") != "refresh-1" {
					t.Errorf("bad refresh token: %v", r.Form)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token": "access-2", "expires_in": "7200", "token_type": "Bearer",
				})
				return
			}
			http.Error(w, `{"error":"unsupported_grant_type"}`, http.StatusBadRequest)
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer access-fallback" {
				t.Errorf("bad auth header: %q", r.Header.Get("Authorization"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"mail": "graph@example.com"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := DefaultConfig("client-id", "client-secret", "", "", "https://app.example/cb")
	cfg.Gmail.AuthURL = srv.URL + "/auth"
	cfg.Gmail.TokenURL = srv.URL + "/token"
	cfg.Gmail.UserInfoURL = srv.URL + "/userinfo"
	cfg.Outlook.AuthURL = srv.URL + "/auth"
	cfg.Outlook.TokenURL = srv.URL + "/token"
	cfg.Outlook.UserInfoURL = srv.URL + "/userinfo"
	c := New(cfg)

	token, err := c.Exchange(context.Background(), ProviderGmail, "code-1", "https://app.example/cb", "verifier-1")
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken != "access-1" || token.RefreshToken != "refresh-1" || token.ExpiresIn != 3600 {
		t.Fatalf("unexpected token: %+v", token)
	}
	email, err := c.UserEmail(context.Background(), ProviderGmail, token)
	if err != nil || email != "bills@example.com" {
		t.Fatalf("email = %q, err = %v", email, err)
	}

	refreshed, err := c.Refresh(context.Background(), ProviderGmail, "refresh-1")
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.AccessToken != "access-2" || refreshed.ExpiresIn != 7200 || refreshed.RefreshToken != "" {
		t.Fatalf("unexpected refreshed token: %+v", refreshed)
	}
	if len(calls) != 2 || calls[0] != "authorization_code" || calls[1] != "refresh_token" {
		t.Fatalf("unexpected token calls: %v", calls)
	}

	fallback, err := c.UserEmail(context.Background(), ProviderOutlook, Token{AccessToken: "access-fallback"})
	if err != nil || fallback != "graph@example.com" {
		t.Fatalf("fallback email = %q, err = %v", fallback, err)
	}
}

func TestTokenErrorIncludesProviderDescription(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"invalid_grant","error_description":"refresh token expired"}`, http.StatusBadRequest)
	}))
	defer srv.Close()
	cfg := DefaultConfig("id", "secret", "", "", "")
	cfg.Gmail.TokenURL = srv.URL
	c := New(cfg)
	_, err := c.Refresh(context.Background(), ProviderGmail, "old-refresh")
	if err == nil || !strings.Contains(err.Error(), "refresh token expired") {
		t.Fatalf("expected provider error description, got %v", err)
	}
}

func TestUnconfiguredProviderRejected(t *testing.T) {
	c := New(DefaultConfig("", "", "", "", ""))
	if c.Configured(ProviderGmail) || c.Configured(ProviderOutlook) {
		t.Fatal("empty credentials must not be considered configured")
	}
	if _, err := c.AuthURL(ProviderGmail, "state", "https://app/cb", ""); err == nil {
		t.Fatal("expected unconfigured provider error")
	}
}

func TestPKCEChallengeVectorAndVerifier(t *testing.T) {
	if got := CodeChallengeS256("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("S256 challenge = %q", got)
	}
	v1, err := NewCodeVerifier()
	if err != nil {
		t.Fatal(err)
	}
	v2, err := NewCodeVerifier()
	if err != nil {
		t.Fatal(err)
	}
	if len(v1) < 43 || len(v1) > 128 || v1 == v2 {
		t.Fatalf("unexpected verifier: %q / %q", v1, v2)
	}
}

func TestRevokeToken(t *testing.T) {
	var gotToken, gotHint string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse revoke form: %v", err)
		}
		gotToken = r.Form.Get("token")
		gotHint = r.Form.Get("token_type_hint")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	cfg := DefaultConfig("id", "secret", "", "", "")
	cfg.Gmail.RevokeURL = srv.URL + "/revoke"
	c := New(cfg)
	if err := c.Revoke(context.Background(), ProviderGmail, "refresh-1"); err != nil {
		t.Fatal(err)
	}
	if gotToken != "refresh-1" || gotHint != "refresh_token" {
		t.Fatalf("revoke form token=%q hint=%q", gotToken, gotHint)
	}
	if err := c.Revoke(context.Background(), ProviderOutlook, "refresh-2"); err != nil {
		t.Fatalf("provider without revoke endpoint should be a no-op: %v", err)
	}
}
