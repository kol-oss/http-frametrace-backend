package oidc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/kol-oss/http-frametrace-backend/internal/adapters/httpapi"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

type ProviderConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	IssuerURL    string
	Scopes       []string
	Endpoint     oauth2.Endpoint
	UseOIDC      bool
}

type Service struct {
	providers  map[string]*provider
	httpClient *http.Client
}

type provider struct {
	name     string
	cfg      ProviderConfig
	oauth2   oauth2.Config
	verifier *gooidc.IDTokenVerifier
}

func New(googleID, googleSecret, googleRedirect, githubID, githubSecret, githubRedirect string) (*Service, error) {
	s := &Service{providers: map[string]*provider{}, httpClient: &http.Client{Timeout: 10 * time.Second}}
	ctx := context.Background()
	if googleID != "" && googleSecret != "" {
		issuer := "https://accounts.google.com"
		p, err := gooidc.NewProvider(ctx, issuer)
		if err != nil {
			return nil, fmt.Errorf("init google oidc provider: %w", err)
		}
		oc := oauth2.Config{ClientID: googleID, ClientSecret: googleSecret, RedirectURL: googleRedirect, Endpoint: p.Endpoint(), Scopes: []string{gooidc.ScopeOpenID, "profile", "email"}}
		verifier := p.Verifier(&gooidc.Config{ClientID: googleID})
		s.providers["google"] = &provider{name: "google", cfg: ProviderConfig{ClientID: googleID, ClientSecret: googleSecret, RedirectURL: googleRedirect, IssuerURL: issuer, UseOIDC: true}, oauth2: oc, verifier: verifier}
	}
	if githubID != "" && githubSecret != "" {
		oc := oauth2.Config{ClientID: githubID, ClientSecret: githubSecret, RedirectURL: githubRedirect, Endpoint: github.Endpoint, Scopes: []string{"read:user", "user:email"}}
		s.providers["github"] = &provider{name: "github", cfg: ProviderConfig{ClientID: githubID, ClientSecret: githubSecret, RedirectURL: githubRedirect, UseOIDC: false}, oauth2: oc}
	}
	return s, nil
}

func (s *Service) AuthURL(providerName, state, nonce string) (string, error) {
	p, ok := s.providers[providerName]
	if !ok {
		return "", fmt.Errorf("provider %s is not configured", providerName)
	}
	var opts []oauth2.AuthCodeOption
	if p.cfg.UseOIDC {
		opts = append(opts, oauth2.SetAuthURLParam("nonce", nonce))
	}
	return p.oauth2.AuthCodeURL(state, opts...), nil
}

func (s *Service) Exchange(ctx context.Context, providerName, code string) (httpapi.OIDCIdentity, error) {
	p, ok := s.providers[providerName]
	if !ok {
		return httpapi.OIDCIdentity{}, fmt.Errorf("provider %s is not configured", providerName)
	}
	token, err := p.oauth2.Exchange(ctx, code)
	if err != nil {
		return httpapi.OIDCIdentity{}, fmt.Errorf("exchange code: %w", err)
	}
	if p.cfg.UseOIDC {
		rawIDToken, ok := token.Extra("id_token").(string)
		if !ok || rawIDToken == "" {
			return httpapi.OIDCIdentity{}, fmt.Errorf("missing id_token")
		}
		idToken, err := p.verifier.Verify(ctx, rawIDToken)
		if err != nil {
			return httpapi.OIDCIdentity{}, fmt.Errorf("verify id_token: %w", err)
		}
		var claims struct {
			Sub           string `json:"sub"`
			Email         string `json:"email"`
			EmailVerified bool   `json:"email_verified"`
			Name          string `json:"name"`
			Picture       string `json:"picture"`
		}
		if err := idToken.Claims(&claims); err != nil {
			return httpapi.OIDCIdentity{}, fmt.Errorf("decode claims: %w", err)
		}
		if claims.Sub == "" {
			return httpapi.OIDCIdentity{}, fmt.Errorf("missing subject claim")
		}
		var avatar *string
		if claims.Picture != "" {
			avatar = &claims.Picture
		}
		name := claims.Name
		if name == "" {
			name = claims.Email
		}
		if name == "" {
			name = claims.Sub
		}
		return httpapi.OIDCIdentity{Provider: providerName, Subject: claims.Sub, Email: claims.Email, Name: name, AvatarURL: avatar}, nil
	}

	// GitHub: OAuth2 user profile (spec names OIDC; GitHub login is implemented via OAuth2 identity endpoint with verified server-side token exchange).
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return httpapi.OIDCIdentity{}, err
	}
	token.SetAuthHeader(req)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return httpapi.OIDCIdentity{}, fmt.Errorf("github user request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return httpapi.OIDCIdentity{}, fmt.Errorf("github user request failed: %s", resp.Status)
	}
	var gh struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Name      string `json:"name"`
		Email     string `json:"email"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gh); err != nil {
		return httpapi.OIDCIdentity{}, fmt.Errorf("decode github user: %w", err)
	}
	email := gh.Email
	if email == "" {
		email = fetchGitHubEmail(ctx, s.httpClient, token)
	}
	name := gh.Name
	if strings.TrimSpace(name) == "" {
		name = gh.Login
	}
	if name == "" {
		name = fmt.Sprintf("github-%d", gh.ID)
	}
	var avatar *string
	if gh.AvatarURL != "" {
		avatar = &gh.AvatarURL
	}
	return httpapi.OIDCIdentity{Provider: providerName, Subject: fmt.Sprintf("%d", gh.ID), Email: email, Name: name, AvatarURL: avatar}, nil
}

func fetchGitHubEmail(ctx context.Context, client *http.Client, token *oauth2.Token) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user/emails", nil)
	if err != nil {
		return ""
	}
	token.SetAuthHeader(req)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ""
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&emails); err != nil {
		return ""
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			return e.Email
		}
	}
	for _, e := range emails {
		if e.Verified {
			return e.Email
		}
	}
	return ""
}
