package oidcauth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var (
	ErrStateMismatch   = errors.New("invalid or expired OIDC state")
	ErrMissingCode     = errors.New("missing authorization code")
	ErrNonceMismatch   = errors.New("OIDC nonce mismatch")
	ErrMissingUsername = errors.New("username claim not found in OIDC response")
	ErrGroupNotAllowed = errors.New("user does not belong to an allowed OIDC group")
)

const stateTTL = 10 * time.Minute

type Config struct {
	IssuerURL     string
	ClientID      string
	ClientSecret  string
	RedirectURL   string
	Scopes        []string
	UsernameClaim string
	GroupsClaim   string
	AllowedGroups []string
	HTTPClient    *http.Client
}

type Identity struct {
	Subject  string
	Username string
	Groups   []string
	ReturnTo string
}

type authSession struct {
	nonce        string
	codeVerifier string
	returnTo     string
	expiresAt    time.Time
}

type Provider struct {
	cfg        Config
	httpClient *http.Client

	initMu       sync.Mutex
	oidcProvider *oidc.Provider
	oauth2Config oauth2.Config
	verifier     *oidc.IDTokenVerifier

	stateMu sync.Mutex
	states  map[string]authSession
}

func NewProvider(cfg Config) *Provider {
	if cfg.UsernameClaim == "" {
		cfg.UsernameClaim = "preferred_username"
	}
	if cfg.GroupsClaim == "" {
		cfg.GroupsClaim = "groups"
	}
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = []string{oidc.ScopeOpenID, "profile", "email"}
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}

	return &Provider{
		cfg:        cfg,
		httpClient: httpClient,
		states:     make(map[string]authSession),
	}
}

// Init performs OIDC discovery against the configured issuer URL.
// It is safe to call multiple times; if startup discovery fails (e.g. IdP is still booting),
// subsequent auth requests will retry discovery automatically.
func (p *Provider) Init(ctx context.Context) error {
	p.initMu.Lock()
	defer p.initMu.Unlock()

	if p.oidcProvider != nil {
		return nil
	}

	oidcCtx := oidc.ClientContext(ctx, p.httpClient)
	provider, err := oidc.NewProvider(oidcCtx, p.cfg.IssuerURL)
	if err != nil {
		return fmt.Errorf("oidc discovery failed for %s: %w", p.cfg.IssuerURL, err)
	}

	p.oidcProvider = provider
	p.oauth2Config = oauth2.Config{
		ClientID:     p.cfg.ClientID,
		ClientSecret: p.cfg.ClientSecret,
		RedirectURL:  p.cfg.RedirectURL,
		Endpoint:     provider.Endpoint(),
		Scopes:       p.cfg.Scopes,
	}
	p.verifier = provider.Verifier(&oidc.Config{
		ClientID: p.cfg.ClientID,
	})
	return nil
}

// StartAuth generates an OIDC authorization URL along with the state token to store in a browser cookie.
func (p *Provider) StartAuth(ctx context.Context, returnTo string) (authURL string, state string, err error) {
	if err := p.Init(ctx); err != nil {
		return "", "", err
	}

	state, err = randomToken(32)
	if err != nil {
		return "", "", fmt.Errorf("generate state: %w", err)
	}
	nonce, err := randomToken(32)
	if err != nil {
		return "", "", fmt.Errorf("generate nonce: %w", err)
	}
	verifier := oauth2.GenerateVerifier()

	p.saveState(state, authSession{
		nonce:        nonce,
		codeVerifier: verifier,
		returnTo:     sanitizeReturnTo(returnTo),
		expiresAt:    time.Now().Add(stateTTL),
	})

	p.initMu.Lock()
	oauthCfg := p.oauth2Config
	p.initMu.Unlock()

	authURL = oauthCfg.AuthCodeURL(
		state,
		oidc.Nonce(nonce),
		oauth2.S256ChallengeOption(verifier),
	)
	return authURL, state, nil
}

// CompleteAuth validates the callback state, exchanges the code for tokens, verifies the ID token
// (falling back to UserInfo if needed), and enforces group restrictions.
func (p *Provider) CompleteAuth(ctx context.Context, cookieState, queryState, code string) (*Identity, error) {
	if err := p.Init(ctx); err != nil {
		return nil, err
	}

	if cookieState == "" || queryState == "" || subtle.ConstantTimeCompare([]byte(cookieState), []byte(queryState)) != 1 {
		return nil, ErrStateMismatch
	}

	sess, ok := p.consumeState(queryState)
	if !ok {
		return nil, ErrStateMismatch
	}

	if code == "" {
		return nil, ErrMissingCode
	}

	p.initMu.Lock()
	oauthCfg := p.oauth2Config
	verifier := p.verifier
	oidcProvider := p.oidcProvider
	p.initMu.Unlock()

	oidcCtx := oidc.ClientContext(ctx, p.httpClient)

	token, err := oauthCfg.Exchange(oidcCtx, code, oauth2.VerifierOption(sess.codeVerifier))
	if err != nil {
		return nil, fmt.Errorf("token exchange failed: %w", err)
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return nil, errors.New("missing id_token in token response")
	}

	idToken, err := verifier.Verify(oidcCtx, rawIDToken)
	if err != nil {
		return nil, fmt.Errorf("id_token verification failed: %w", err)
	}

	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(sess.nonce)) != 1 {
		return nil, ErrNonceMismatch
	}

	claims := make(map[string]any)
	if err := idToken.Claims(&claims); err != nil {
		return nil, fmt.Errorf("parse id_token claims: %w", err)
	}

	needUsername := extractStringClaim(claims, p.cfg.UsernameClaim) == ""
	needGroups := len(p.cfg.AllowedGroups) > 0 && len(extractStringSliceClaim(claims, p.cfg.GroupsClaim)) == 0
	var userInfoErr error
	if needUsername || needGroups {
		userInfo, err := oidcProvider.UserInfo(oidcCtx, oauth2.StaticTokenSource(token))
		if err != nil {
			userInfoErr = err
		} else {
			uiClaims := make(map[string]any)
			if err := userInfo.Claims(&uiClaims); err != nil {
				userInfoErr = err
			} else {
				for k, v := range uiClaims {
					if existing, exists := claims[k]; !exists || isEmptyClaim(existing) {
						claims[k] = v
					}
				}
			}
		}
	}

	username := extractStringClaim(claims, p.cfg.UsernameClaim)
	if username == "" {
		if userInfoErr != nil {
			return nil, fmt.Errorf("%w: claim %q (userinfo error: %v)", ErrMissingUsername, p.cfg.UsernameClaim, userInfoErr)
		}
		return nil, fmt.Errorf("%w: claim %q", ErrMissingUsername, p.cfg.UsernameClaim)
	}

	groups := extractStringSliceClaim(claims, p.cfg.GroupsClaim)
	if len(p.cfg.AllowedGroups) > 0 && !hasAllowedGroup(groups, p.cfg.AllowedGroups) {
		if userInfoErr != nil {
			return nil, fmt.Errorf("%w: claim %q got %v, allowed %v (userinfo error: %v)",
				ErrGroupNotAllowed, p.cfg.GroupsClaim, groups, p.cfg.AllowedGroups, userInfoErr)
		}
		return nil, fmt.Errorf("%w: claim %q got %v, allowed %v",
			ErrGroupNotAllowed, p.cfg.GroupsClaim, groups, p.cfg.AllowedGroups)
	}

	return &Identity{
		Subject:  idToken.Subject,
		Username: username,
		Groups:   groups,
		ReturnTo: sess.returnTo,
	}, nil
}

func (p *Provider) saveState(state string, sess authSession) {
	p.stateMu.Lock()
	defer p.stateMu.Unlock()

	now := time.Now()
	for k, v := range p.states {
		if now.After(v.expiresAt) {
			delete(p.states, k)
		}
	}
	p.states[state] = sess
}

func (p *Provider) consumeState(state string) (authSession, bool) {
	p.stateMu.Lock()
	defer p.stateMu.Unlock()

	sess, ok := p.states[state]
	if !ok {
		return authSession{}, false
	}
	delete(p.states, state)
	if time.Now().After(sess.expiresAt) {
		return authSession{}, false
	}
	return sess, true
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func sanitizeReturnTo(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return "/"
	}
	return raw
}

func isEmptyClaim(v any) bool {
	if v == nil {
		return true
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val) == ""
	case []any:
		return len(val) == 0
	case []string:
		return len(val) == 0
	}
	return false
}

func extractStringClaim(claims map[string]any, key string) string {
	v, ok := claims[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func extractStringSliceClaim(claims map[string]any, key string) []string {
	v, ok := claims[key]
	if !ok || v == nil {
		return nil
	}
	switch val := v.(type) {
	case []string:
		return val
	case []any:
		out := make([]string, 0, len(val))
		for _, item := range val {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if val != "" {
			return []string{val}
		}
	}
	return nil
}

func hasAllowedGroup(userGroups, allowedGroups []string) bool {
	for _, g := range userGroups {
		if slices.Contains(allowedGroups, g) {
			return true
		}
	}
	return false
}
