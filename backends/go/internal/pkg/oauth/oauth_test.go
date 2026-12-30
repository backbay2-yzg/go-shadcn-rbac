package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBuildAuthorizeURLRedirectGuard(t *testing.T) {
	p := ProviderConfig{
		Key:         "corp",
		Type:        "oidc",
		ClientID:    "cid",
		AuthURL:     "https://idp.example.com/authorize",
		RedirectURL: "https://app.example.com/oauth/callback",
	}
	if _, err := p.BuildAuthorizeURL("st", "ver", "https://evil.example.com/steal"); err == nil {
		t.Fatal("expected mismatched redirectURI to be rejected")
	}
	u, err := p.BuildAuthorizeURL("st", "ver", "")
	if err != nil {
		t.Fatalf("BuildAuthorizeURL: %v", err)
	}
	if !strings.Contains(u, "redirect_uri=https%3A%2F%2Fapp.example.com%2Foauth%2Fcallback") || !strings.Contains(u, "code_challenge_method=S256") {
		t.Fatalf("unexpected authorize URL: %s", u)
	}
}

func TestExchangeAndFetchUserPrecisionVerifiedAndSSRF(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"tok123"}`))
		case "/userinfo":
			w.Header().Set("Content-Type", "application/json")
			// Numeric ID > 2^53 (9007199254740993) must preserve exact digits via UseNumber
			_, _ = w.Write([]byte(`{"id":9007199254740993,"name":"Alice","email":"alice@example.com","email_verified":true}`))
		case "/token-err":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(strings.Repeat("x", 1000)))
		}
	}))
	defer srv.Close()

	// Blocked when AllowPrivateOutbound=false
	pBlocked := ProviderConfig{
		Key:         "test",
		Type:        "oidc",
		ClientID:    "cid",
		TokenURL:    srv.URL + "/token",
		UserInfoURL: srv.URL + "/userinfo",
	}
	if _, err := pBlocked.ExchangeAndFetchUser(context.Background(), "code1", "ver1", ""); err == nil {
		t.Fatal("expected loopback OAuth token endpoint blocked when AllowPrivateOutbound=false")
	}

	pOK := pBlocked
	pOK.AllowPrivateOutbound = true
	ext, err := pOK.ExchangeAndFetchUser(context.Background(), "code1", "ver1", "")
	if err != nil {
		t.Fatalf("ExchangeAndFetchUser: %v", err)
	}
	if ext.OpenID != "9007199254740993" {
		t.Fatalf("OpenID precision lost: got %q", ext.OpenID)
	}
	if !ext.EmailVerified || ext.Email != "alice@example.com" {
		t.Fatalf("unexpected user: %+v", ext)
	}

	// Upstream error body must be truncated
	pErr := pOK
	pErr.TokenURL = srv.URL + "/token-err"
	_, err = pErr.ExchangeAndFetchUser(context.Background(), "code1", "", "")
	if err == nil || len(err.Error()) > 350 {
		t.Fatalf("expected truncated error body, got len=%d err=%v", len(err.Error()), err)
	}
}

func TestExchangeGitHubPrivateEmailFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"gh_tok"}`))
		case "/user":
			// Private GitHub email: email is null on /user
			_, _ = w.Write([]byte(`{"id":123456,"login":"octocat","email":null}`))
		case "/user/emails":
			_, _ = w.Write([]byte(`[
				{"email":"other@example.com","primary":false,"verified":true},
				{"email":"primary@example.com","primary":true,"verified":true}
			]`))
		case "/user-no-emails":
			_, _ = w.Write([]byte(`{"id":789,"login":"ghost","email":"public@example.com"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	p := ProviderConfig{
		Key:                  "github",
		Type:                 "github",
		ClientID:             "cid",
		TokenURL:             srv.URL + "/token",
		UserInfoURL:          srv.URL + "/user",
		AllowPrivateOutbound: true,
	}
	ext, err := p.ExchangeAndFetchUser(context.Background(), "c1", "", "")
	if err != nil {
		t.Fatalf("github exchange: %v", err)
	}
	if ext.Email != "primary@example.com" || !ext.EmailVerified {
		t.Fatalf("expected primary verified email from /user/emails, got %+v", ext)
	}

	// Mock server returning 404 for /emails must not break exchange
	p404 := p
	p404.UserInfoURL = srv.URL + "/user-no-emails"
	ext404, err := p404.ExchangeAndFetchUser(context.Background(), "c2", "", "")
	if err != nil {
		t.Fatalf("github 404 emails fallback failed: %v", err)
	}
	if ext404.Email != "public@example.com" || ext404.EmailVerified {
		t.Fatalf("unexpected 404 fallback user: %+v", ext404)
	}
}
