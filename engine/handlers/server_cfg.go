package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/utils"
)

type ServerConfig struct {
	DefaultTheme             string `json:"default_theme"`
	ForceTZ                  string `json:"force_tz,omitempty"`
	OIDCEnabled              bool   `json:"oidc_enabled"`
	OIDCProviderName         string `json:"oidc_provider_name,omitempty"`
	OIDCDisablePasswordLogin bool   `json:"oidc_disable_password_login"`
}

func GetCfgHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var forceTZ string
		if loc := cfg.ForceTZ(); loc != nil {
			forceTZ = loc.String()
		}
		utils.WriteJSON(w, http.StatusOK, ServerConfig{
			DefaultTheme:             cfg.DefaultTheme(),
			ForceTZ:                  forceTZ,
			OIDCEnabled:              cfg.OIDCEnabled(),
			OIDCProviderName:         cfg.OIDCProviderName(),
			OIDCDisablePasswordLogin: cfg.OIDCEnabled() && cfg.OIDCDisablePasswordLogin(),
		})
	}
}
