package cfg

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig_OIDCDefaultsAndValidation(t *testing.T) {
	t.Run("disabled ignores disable password login", func(t *testing.T) {
		env := map[string]string{
			OIDC_ENABLED_ENV:                "false",
			OIDC_DISABLE_PASSWORD_LOGIN_ENV: "true",
		}
		c, err := loadConfig(func(k string) string { return env[k] }, "test")
		require.NoError(t, err)
		assert.False(t, c.oidcEnabled)
		assert.False(t, c.oidcDisablePasswordLogin)
	})

	t.Run("enabled requires issuer, client id, redirect url", func(t *testing.T) {
		env := map[string]string{
			OIDC_ENABLED_ENV:    "true",
			OIDC_ISSUER_URL_ENV: "https://auth.example.com",
		}
		_, err := loadConfig(func(k string) string { return env[k] }, "test")
		require.Error(t, err)
	})

	t.Run("enabled with allowed groups adds groups scope automatically", func(t *testing.T) {
		env := map[string]string{
			OIDC_ENABLED_ENV:                "true",
			OIDC_ISSUER_URL_ENV:             "https://auth.example.com",
			OIDC_CLIENT_ID_ENV:              "koito",
			OIDC_CLIENT_SECRET_ENV:          "secret",
			OIDC_REDIRECT_URL_ENV:           "https://koito.example.com/apis/web/v1/auth/oidc/callback",
			OIDC_ALLOWED_GROUPS_ENV:         "koito-admins, family",
			OIDC_PROVIDER_NAME_ENV:          "Authelia",
			OIDC_DISABLE_PASSWORD_LOGIN_ENV: "true",
		}
		c, err := loadConfig(func(k string) string { return env[k] }, "test")
		require.NoError(t, err)
		assert.True(t, c.oidcEnabled)
		assert.Equal(t, "preferred_username", c.oidcUsernameClaim)
		assert.Equal(t, "groups", c.oidcGroupsClaim)
		assert.Equal(t, []string{"koito-admins", "family"}, c.oidcAllowedGroups)
		assert.Equal(t, []string{"openid", "profile", "email", "groups"}, c.oidcScopes)
		assert.Equal(t, "Authelia", c.oidcProviderName)
		assert.True(t, c.oidcDisablePasswordLogin)
	})

	t.Run("custom scopes ensures openid is included", func(t *testing.T) {
		env := map[string]string{
			OIDC_ENABLED_ENV:      "true",
			OIDC_ISSUER_URL_ENV:   "https://auth.example.com",
			OIDC_CLIENT_ID_ENV:    "koito",
			OIDC_REDIRECT_URL_ENV: "https://koito.example.com/apis/web/v1/auth/oidc/callback",
			OIDC_SCOPES_ENV:       "profile, email",
		}
		c, err := loadConfig(func(k string) string { return env[k] }, "test")
		require.NoError(t, err)
		assert.Equal(t, []string{"openid", "profile", "email"}, c.oidcScopes)
	})
}
