package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/oidcauth"
	"github.com/gabehf/koito/internal/utils"
)

const oidcStateCookieName = "koito_oidc_state"

func OIDCLoginHandler(provider *oidcauth.Provider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		if provider == nil {
			utils.WriteError(w, "OIDC is not enabled", http.StatusNotFound)
			return
		}

		returnTo := r.URL.Query().Get("return_to")
		authURL, state, err := provider.StartAuth(ctx, returnTo)
		if err != nil {
			l.Error().Err(err).Msg("OIDCLoginHandler: Failed to initiate OIDC login")
			redirectWithOIDCError(w, r, "Failed to contact OIDC provider")
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     oidcStateCookieName,
			Value:    state,
			Path:     "/",
			MaxAge:   600,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isSecureRequest(r),
		})

		http.Redirect(w, r, authURL, http.StatusFound)
	}
}

func OIDCCallbackHandler(store db.UserStore, provider *oidcauth.Provider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		if provider == nil {
			utils.WriteError(w, "OIDC is not enabled", http.StatusNotFound)
			return
		}

		var cookieState string
		if c, err := r.Cookie(oidcStateCookieName); err == nil {
			cookieState = c.Value
		}
		// Always clear the one-time OIDC state cookie
		http.SetCookie(w, &http.Cookie{
			Name:     oidcStateCookieName,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isSecureRequest(r),
		})

		if oidcErr := r.URL.Query().Get("error"); oidcErr != "" {
			desc := r.URL.Query().Get("error_description")
			l.Warn().Str("oidc_error", oidcErr).Str("description", desc).Msg("OIDCCallbackHandler: Provider returned error")
			msg := "OIDC login failed"
			if desc != "" {
				msg = desc
			}
			redirectWithOIDCError(w, r, msg)
			return
		}

		queryState := r.URL.Query().Get("state")
		code := r.URL.Query().Get("code")

		identity, err := provider.CompleteAuth(ctx, cookieState, queryState, code)
		if err != nil {
			l.Warn().Err(err).Msg("OIDCCallbackHandler: OIDC authentication failed")
			switch {
			case errors.Is(err, oidcauth.ErrStateMismatch):
				redirectWithOIDCError(w, r, "Login session expired or invalid, please try again")
			case errors.Is(err, oidcauth.ErrGroupNotAllowed):
				redirectWithOIDCError(w, r, "Access denied: account is not in an allowed group")
			case errors.Is(err, oidcauth.ErrMissingUsername):
				redirectWithOIDCError(w, r, "OIDC provider did not return a username")
			default:
				redirectWithOIDCError(w, r, "OIDC authentication failed")
			}
			return
		}

		user, err := store.GetUserByUsername(ctx, identity.Username)
		if err != nil {
			l.Error().Err(err).Msg("OIDCCallbackHandler: Database error fetching user")
			redirectWithOIDCError(w, r, "Internal error during login")
			return
		}
		if user == nil {
			l.Warn().Str("username", identity.Username).Msg("OIDCCallbackHandler: No matching Koito user found")
			redirectWithOIDCError(w, r, "No matching Koito account found for user")
			return
		}

		expiresAt := time.Now().Add(30 * 24 * time.Hour)
		session, err := store.SaveSession(ctx, user.ID, expiresAt, true)
		if err != nil {
			l.Error().Err(err).Msg("OIDCCallbackHandler: Failed to create session")
			redirectWithOIDCError(w, r, "Failed to create login session")
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "koito_session",
			Value:    session.ID.String(),
			Expires:  expiresAt,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isSecureRequest(r),
		})

		l.Info().Msgf("OIDCCallbackHandler: User '%s' (ID %d) authenticated via OIDC", user.Username, user.ID)
		http.Redirect(w, r, identity.ReturnTo, http.StatusFound)
	}
}

func redirectWithOIDCError(w http.ResponseWriter, r *http.Request, message string) {
	target := "/?oidc_error=" + url.QueryEscape(message)
	http.Redirect(w, r, target, http.StatusFound)
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
