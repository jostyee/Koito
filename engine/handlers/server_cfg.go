package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/utils"
)

type ServerConfig struct {
	DefaultTheme             string `json:"default_theme"`
	OIDCEnabled              bool   `json:"oidc_enabled"`
	OIDCProviderName         string `json:"oidc_provider_name,omitempty"`
	OIDCDisablePasswordLogin bool   `json:"oidc_disable_password_login"`
}

func GetCfgHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.WriteJSON(w, http.StatusOK, ServerConfig{
			DefaultTheme:             cfg.DefaultTheme(),
			OIDCEnabled:              cfg.OIDCEnabled(),
			OIDCProviderName:         cfg.OIDCProviderName(),
			OIDCDisablePasswordLogin: cfg.OIDCEnabled() && cfg.OIDCDisablePasswordLogin(),
		})
	}
}
