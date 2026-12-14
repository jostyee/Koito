package oidcauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockOIDCServer struct {
	server           *httptest.Server
	privKey          *rsa.PrivateKey
	idTokenClaims    map[string]any
	userInfoClaims   map[string]any
	overrideNonce    string
	lastChallenge    string
	lastCodeVerifier string
}

func newMockOIDCServer(t *testing.T) *mockOIDCServer {
	t.Helper()

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	m := &mockOIDCServer{
		privKey:        privKey,
		idTokenClaims:  map[string]any{},
		userInfoClaims: map[string]any{},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                m.server.URL,
			"authorization_endpoint":                m.server.URL + "/authorize",
			"token_endpoint":                        m.server.URL + "/token",
			"userinfo_endpoint":                     m.server.URL + "/userinfo",
			"jwks_uri":                              m.server.URL + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})

	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		jwk := jose.JSONWebKey{
			Key:       &m.privKey.PublicKey,
			KeyID:     "test-key-1",
			Algorithm: string(jose.RS256),
			Use:       "sig",
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{jwk}})
	})

	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		m.lastCodeVerifier = r.FormValue("code_verifier")

		// Verify PKCE S256 challenge if one was recorded
		if m.lastChallenge != "" {
			sum := sha256.Sum256([]byte(m.lastCodeVerifier))
			computed := base64.RawURLEncoding.EncodeToString(sum[:])
			if computed != m.lastChallenge {
				http.Error(w, "invalid code_verifier", http.StatusBadRequest)
				return
			}
		}

		claims := map[string]any{
			"iss": m.server.URL,
			"sub": "user-sub-123",
			"aud": "koito-client",
			"exp": time.Now().Add(time.Hour).Unix(),
			"iat": time.Now().Unix(),
		}
		for k, v := range m.idTokenClaims {
			claims[k] = v
		}
		if m.overrideNonce != "" {
			claims["nonce"] = m.overrideNonce
		}

		rawIDToken := m.signJWT(t, claims)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "mock-access-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
			"id_token":     rawIDToken,
		})
	})

	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		claims := map[string]any{
			"sub": "user-sub-123",
		}
		for k, v := range m.userInfoClaims {
			claims[k] = v
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(claims)
	})

	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockOIDCServer) signJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: m.privKey, KeyID: "test-key-1"}},
		(&jose.SignerOptions{}).WithType("JWT"),
	)
	require.NoError(t, err)

	payload, err := json.Marshal(claims)
	require.NoError(t, err)

	jwsObj, err := signer.Sign(payload)
	require.NoError(t, err)

	compact, err := jwsObj.CompactSerialize()
	require.NoError(t, err)
	return compact
}

func TestOIDCAuthFlow_IDTokenClaims(t *testing.T) {
	mock := newMockOIDCServer(t)
	p := NewProvider(Config{
		IssuerURL:     mock.server.URL,
		ClientID:      "koito-client",
		ClientSecret:  "koito-secret",
		RedirectURL:   "https://koito.example.com/apis/web/v1/auth/oidc/callback",
		Scopes:        []string{"openid", "profile", "email", "groups"},
		UsernameClaim: "preferred_username",
		GroupsClaim:   "groups",
		AllowedGroups: []string{"koito-admins"},
		HTTPClient:    mock.server.Client(),
	})

	ctx := context.Background()
	authURL, state, err := p.StartAuth(ctx, "/charts?period=month")
	require.NoError(t, err)

	parsed, err := url.Parse(authURL)
	require.NoError(t, err)
	q := parsed.Query()
	assert.Equal(t, state, q.Get("state"))
	assert.Equal(t, "S256", q.Get("code_challenge_method"))
	assert.NotEmpty(t, q.Get("code_challenge"))
	assert.NotEmpty(t, q.Get("nonce"))

	mock.lastChallenge = q.Get("code_challenge")
	mock.idTokenClaims = map[string]any{
		"nonce":              q.Get("nonce"),
		"preferred_username": "alice",
		"groups":             []string{"users", "koito-admins"},
	}

	id, err := p.CompleteAuth(ctx, state, state, "auth-code-123")
	require.NoError(t, err)
	assert.Equal(t, "alice", id.Username)
	assert.Equal(t, "/charts?period=month", id.ReturnTo)
	assert.Equal(t, []string{"users", "koito-admins"}, id.Groups)

	// Replaying the same state must fail
	_, err = p.CompleteAuth(ctx, state, state, "auth-code-123")
	assert.ErrorIs(t, err, ErrStateMismatch)
}

func TestOIDCAuthFlow_UserInfoFallback(t *testing.T) {
	mock := newMockOIDCServer(t)
	p := NewProvider(Config{
		IssuerURL:     mock.server.URL,
		ClientID:      "koito-client",
		RedirectURL:   "https://koito.example.com/apis/web/v1/auth/oidc/callback",
		Scopes:        []string{"openid", "profile", "email", "groups"},
		UsernameClaim: "preferred_username",
		GroupsClaim:   "groups",
		AllowedGroups: []string{"music"},
		HTTPClient:    mock.server.Client(),
	})

	ctx := context.Background()
	authURL, state, err := p.StartAuth(ctx, "")
	require.NoError(t, err)

	parsed, err := url.Parse(authURL)
	require.NoError(t, err)
	q := parsed.Query()
	mock.lastChallenge = q.Get("code_challenge")

	// ID token only has nonce, no preferred_username or groups (common Authelia default)
	mock.idTokenClaims = map[string]any{
		"nonce": q.Get("nonce"),
	}
	mock.userInfoClaims = map[string]any{
		"preferred_username": "bob",
		"groups":             []string{"music"},
	}

	id, err := p.CompleteAuth(ctx, state, state, "auth-code-456")
	require.NoError(t, err)
	assert.Equal(t, "bob", id.Username)
	assert.Equal(t, "/", id.ReturnTo)
}

func TestOIDCAuthFlow_GroupRejected(t *testing.T) {
	mock := newMockOIDCServer(t)
	p := NewProvider(Config{
		IssuerURL:     mock.server.URL,
		ClientID:      "koito-client",
		RedirectURL:   "https://koito.example.com/apis/web/v1/auth/oidc/callback",
		UsernameClaim: "preferred_username",
		GroupsClaim:   "groups",
		AllowedGroups: []string{"koito-admins"},
		HTTPClient:    mock.server.Client(),
	})

	ctx := context.Background()
	authURL, state, err := p.StartAuth(ctx, "/")
	require.NoError(t, err)

	parsed, err := url.Parse(authURL)
	require.NoError(t, err)
	q := parsed.Query()
	mock.lastChallenge = q.Get("code_challenge")
	mock.idTokenClaims = map[string]any{
		"nonce":              q.Get("nonce"),
		"preferred_username": "charlie",
		"groups":             []string{"guests"},
	}

	_, err = p.CompleteAuth(ctx, state, state, "auth-code-789")
	assert.ErrorIs(t, err, ErrGroupNotAllowed)
}

func TestOIDCAuthFlow_StateAndNonceValidation(t *testing.T) {
	mock := newMockOIDCServer(t)
	p := NewProvider(Config{
		IssuerURL:   mock.server.URL,
		ClientID:    "koito-client",
		RedirectURL: "https://koito.example.com/apis/web/v1/auth/oidc/callback",
		HTTPClient:  mock.server.Client(),
	})

	ctx := context.Background()
	authURL, state, err := p.StartAuth(ctx, "/")
	require.NoError(t, err)

	// Mismatched cookie vs query state
	_, err = p.CompleteAuth(ctx, "wrong-cookie", state, "code")
	assert.ErrorIs(t, err, ErrStateMismatch)

	// Mismatched nonce
	parsed, err := url.Parse(authURL)
	require.NoError(t, err)
	mock.lastChallenge = parsed.Query().Get("code_challenge")
	mock.overrideNonce = "wrong-nonce"
	mock.idTokenClaims = map[string]any{"preferred_username": "alice"}

	_, err = p.CompleteAuth(ctx, state, state, "code")
	assert.ErrorIs(t, err, ErrNonceMismatch)
}

func TestSanitizeReturnTo(t *testing.T) {
	assert.Equal(t, "/", sanitizeReturnTo(""))
	assert.Equal(t, "/", sanitizeReturnTo("https://evil.com"))
	assert.Equal(t, "/", sanitizeReturnTo("//evil.com/path"))
	assert.Equal(t, "/", sanitizeReturnTo("relative/path"))
	assert.Equal(t, "/charts?period=week", sanitizeReturnTo("/charts?period=week"))
}
