package auth

import (
	"net/http"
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

// NewHandler wires the handler to its service and session config.
func NewHandler(svc *Service, cfg Config) *Handler {
	if cfg.TTL <= 0 {
		cfg.TTL = defaultSessionTTL
	}
	if cfg.CookieName == "" {
		cfg.CookieName = defaultCookieName
	}
	return &Handler{svc: svc, cfg: cfg}
}

// Register answers POST /api/auth/register → 201 with the user and a new
// session cookie (registration logs the user in).
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var in RegisterInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	u, session, err := h.svc.Register(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	h.setSessionCookie(w, session)
	httpx.WriteJSON(w, http.StatusCreated, u)
}

// Login answers POST /api/auth/login → 200 with the user and a new session.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var in LoginInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	u, session, err := h.svc.Login(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	h.setSessionCookie(w, session)
	httpx.WriteJSON(w, http.StatusOK, u)
}

// Logout answers POST /api/auth/logout → 204 and always clears the cookie.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(h.cfg.CookieName); err == nil {
		if err := h.svc.Logout(r.Context(), cookie.Value); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}

	h.clearSessionCookie(w)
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

// RequireAuth rejects requests without a valid session before they reach
// the wrapped handler, and stores the authenticated user in the context.
func (h *Handler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(h.cfg.CookieName)
		if err != nil || cookie.Value == "" {
			httpx.WriteError(w, r, apperr.Unauthorized("authentication required"))
			return
		}

		u, err := h.svc.Authenticate(r.Context(), cookie.Value)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		next.ServeHTTP(w, r.WithContext(withUser(r.Context(), u)))
	})
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, session Session) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.cfg.CookieName,
		Value:    session.Token,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cfg.Secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  session.ExpiresAt,
		MaxAge:   int(h.cfg.TTL.Seconds()),
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.cfg.CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cfg.Secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(1, 0),
		MaxAge:   -1,
	})
}
