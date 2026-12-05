package auth

import (
	"net/http"
	"strings"
	"time"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/httpx"
)

// Handler exposes the auth endpoints and the authentication middleware.
// It is the only file of the slice that knows net/http and cookies.
type Handler struct {
	svc *Service
	cfg Config
}

// NewHandler wires the handler to its service and auth config.
func NewHandler(svc *Service, cfg Config) *Handler {
	if cfg.AccessTTL <= 0 {
		cfg.AccessTTL = defaultAccessTTL
	}
	if cfg.RefreshTTL <= 0 {
		cfg.RefreshTTL = defaultRefreshTTL
	}
	if cfg.RefreshCookieName == "" {
		cfg.RefreshCookieName = defaultRefreshCookieName
	}
	return &Handler{svc: svc, cfg: cfg}
}

// Register answers POST /api/auth/register → 201 with the user + access
// token in the body and a new refresh token in the cookie.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var in RegisterInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	resp, refresh, err := h.svc.Register(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	h.setRefreshCookie(w, refresh)
	h.setSessionHintCookie(w, refresh)
	httpx.WriteJSON(w, http.StatusCreated, resp)
}

// Login answers POST /api/auth/login → 200 with the user + access token
// in the body and a new refresh token in the cookie.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var in LoginInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	resp, refresh, err := h.svc.Login(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	h.setRefreshCookie(w, refresh)
	h.setSessionHintCookie(w, refresh)
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// Refresh answers POST /api/auth/refresh → 200 with a new access token in
// the body and a rotated refresh token in the cookie. The old refresh
// token is invalidated atomically.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(h.cfg.RefreshCookieName)
	if err != nil || cookie.Value == "" {
		httpx.WriteError(w, r, apperr.Unauthorized("invalid or expired refresh token"))
		return
	}

	resp, refresh, err := h.svc.Refresh(r.Context(), cookie.Value)
	if err != nil {
		// Always clear the cookies on a failed refresh so the browser
		// stops sending an invalid token on every request and the SPA
		// knows, without asking again, that the session is over.
		h.clearRefreshCookie(w)
		h.clearSessionHintCookie(w)
		httpx.WriteError(w, r, err)
		return
	}

	h.setRefreshCookie(w, refresh)
	h.setSessionHintCookie(w, refresh)
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// Logout answers POST /api/auth/logout → 204 and always clears the cookie.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(h.cfg.RefreshCookieName); err == nil {
		if err := h.svc.Logout(r.Context(), cookie.Value); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}

	h.clearRefreshCookie(w)
	h.clearSessionHintCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// Me answers GET /api/auth/me with the user RequireAuth put in the context.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperr.Unauthorized("authentication required"))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, u)
}

// RequireAuth rejects requests without a valid access JWT in the
// Authorization: Bearer header before they reach the wrapped handler, and
// stores the authenticated user in the context.
//
// The refresh cookie is intentionally NOT accepted here: the access JWT
// is the only credential that authorises API calls, so a stolen refresh
// cookie alone cannot be used to read or write data.
func (h *Handler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer, ok := bearerToken(r)
		if !ok || bearer == "" {
			httpx.WriteError(w, r, apperr.Unauthorized("authentication required"))
			return
		}

		u, err := h.svc.Authenticate(r.Context(), bearer)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		next.ServeHTTP(w, r.WithContext(withUser(r.Context(), u)))
	})
}

// bearerToken extracts the access JWT from the Authorization header.
// Returns ("", false) when the header is absent or not "Bearer ...".
func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", false
	}
	const prefix = "Bearer "
	if len(h) < len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(h[len(prefix):]), true
}

// setRefreshCookie writes the refresh token as an HttpOnly, Secure
// (in production), SameSite=Lax cookie scoped to /api/auth so it never
// travels with the rest of the API.
//
// When RefreshCookieDomain is empty (the default) the cookie has no
// Domain attribute and is therefore host-only: the browser stores one
// session per host. That is deliberate. Browsers treat "localhost" as a
// public suffix, so `Domain=localhost` is silently DISCARDED when the
// response comes from a subdomain (a login on admin.localhost would keep
// no cookie at all) and is kept host-only on the main host anyway. Set a
// real parent domain (e.g. ".food.test") to share one session across
// subdomains.
func (h *Handler) setRefreshCookie(w http.ResponseWriter, refresh RefreshToken) {
	cookie := &http.Cookie{
		Name:     h.cfg.RefreshCookieName,
		Value:    refresh.Token,
		Path:     "/api/auth",
		HttpOnly: true,
		Secure:   h.cfg.Secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  refresh.ExpiresAt,
		MaxAge:   int(h.cfg.RefreshTTL.Seconds()),
	}
	if h.cfg.RefreshCookieDomain != "" {
		cookie.Domain = h.cfg.RefreshCookieDomain
	}
	http.SetCookie(w, cookie)
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {
	cookie := &http.Cookie{
		Name:     h.cfg.RefreshCookieName,
		Value:    "",
		Path:     "/api/auth",
		HttpOnly: true,
		Secure:   h.cfg.Secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(1, 0),
		MaxAge:   -1,
	}
	if h.cfg.RefreshCookieDomain != "" {
		cookie.Domain = h.cfg.RefreshCookieDomain
	}
	http.SetCookie(w, cookie)
}

// sessionHintCookieName is the JS-readable companion of the refresh
// cookie. It carries no secret (value "1"): it only tells the SPA
// whether a bootstrap refresh is worth attempting, so a logged-out page
// load of /login or /register makes ZERO requests instead of firing a
// refresh 401 + /auth/me 401 pair that the browser console reports as
// errors even though nothing is wrong.
const sessionHintCookieName = "session_hint"

// setSessionHintCookie writes the hint with Path=/ — mandatory, because
// document.cookie only exposes cookies whose path is a prefix of the
// current document, and the SPA lives at /login, /register, /... while
// the refresh cookie is scoped to /api/auth. It mirrors the refresh
// cookie's lifetime and domain so both die together.
func (h *Handler) setSessionHintCookie(w http.ResponseWriter, refresh RefreshToken) {
	cookie := &http.Cookie{
		Name:     sessionHintCookieName,
		Value:    "1",
		Path:     "/",
		Secure:   h.cfg.Secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  refresh.ExpiresAt,
		MaxAge:   int(h.cfg.RefreshTTL.Seconds()),
	}
	if h.cfg.RefreshCookieDomain != "" {
		cookie.Domain = h.cfg.RefreshCookieDomain
	}
	http.SetCookie(w, cookie)
}

// clearSessionHintCookie removes the hint whenever the refresh cookie
// goes away (logout, expired/revoked refresh token), so the SPA and the
// server always agree on the session state.
func (h *Handler) clearSessionHintCookie(w http.ResponseWriter) {
	cookie := &http.Cookie{
		Name:     sessionHintCookieName,
		Value:    "",
		Path:     "/",
		Secure:   h.cfg.Secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(1, 0),
		MaxAge:   -1,
	}
	if h.cfg.RefreshCookieDomain != "" {
		cookie.Domain = h.cfg.RefreshCookieDomain
	}
	http.SetCookie(w, cookie)
}
