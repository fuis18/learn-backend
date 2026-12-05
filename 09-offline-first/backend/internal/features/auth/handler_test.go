package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestHandler() *Handler {
	svc, _ := newTestService()
	return NewHandler(svc, Config{
		AccessSecret:  testAccessSecret,
		AccessTTL:     time.Hour,
		RefreshSecret: testRefreshSecret,
		RefreshTTL:    time.Hour,
	})
}

func postJSON(h http.HandlerFunc, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func refreshCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == "refresh_token" {
			return cookie
		}
	}
	t.Fatal("response did not set the refresh_token cookie")
	return nil
}

func hintCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionHintCookieName {
			return cookie
		}
	}
	t.Fatalf("response did not set the %s cookie", sessionHintCookieName)
	return nil
}

// noHintCookie reports whether the response explicitly DELETES the hint.
func noHintCookie(t *testing.T, rec *httptest.ResponseRecorder) bool {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionHintCookieName {
			return cookie.MaxAge < 0 && cookie.Value == ""
		}
	}
	t.Fatal("response did not touch the session hint cookie")
	return false
}

// The hint is what lets the SPA skip the bootstrap entirely when nobody
// is logged in: it must be JS-readable (NOT HttpOnly), scoped to the
// whole site (Path=/) and it must live and die with the refresh cookie.
func TestSessionHintCookieTracksTheSession(t *testing.T) {
	h := newTestHandler()

	// register → hint set, readable by JS, visible from /login
	register := postJSON(h.Register, "/api/auth/register",
		`{"username":"Ada","email":"ada@example.com","password":"password123"}`)
	if register.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", register.Code, register.Body.String())
	}
	hint := hintCookie(t, register)
	if hint.HttpOnly {
		t.Fatal("session hint must be readable by JS (not HttpOnly)")
	}
	if hint.Path != "/" {
		t.Fatalf("session hint path = %q, want / (document.cookie on /login)", hint.Path)
	}
	if hint.SameSite != http.SameSiteLaxMode {
		t.Fatal("session hint must be SameSite=Lax")
	}
	if hint.MaxAge <= 0 || hint.Value == "" {
		t.Fatalf("unexpected session hint: %+v", hint)
	}
	refresh := refreshCookie(t, register)

	// login → hint set again
	login := postJSON(h.Login, "/api/auth/login",
		`{"email":"ada@example.com","password":"password123"}`)
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", login.Code, login.Body.String())
	}
	if hc := hintCookie(t, login); hc.MaxAge <= 0 {
		t.Fatalf("login must refresh the session hint: %+v", hc)
	}

	// refresh OK → hint kept alive with the new expiry
	refreshReq := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	refreshReq.AddCookie(refresh)
	refreshRec := httptest.NewRecorder()
	h.Refresh(refreshRec, refreshReq)
	if refreshRec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, body = %s", refreshRec.Code, refreshRec.Body.String())
	}
	if hc := hintCookie(t, refreshRec); hc.MaxAge <= 0 {
		t.Fatalf("refresh must keep the session hint: %+v", hc)
	}

	// failed refresh (rotated-away cookie) → hint deleted, so the SPA
	// knows the session is over without asking again
	reuseReq := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	reuseReq.AddCookie(refresh)
	reuseRec := httptest.NewRecorder()
	h.Refresh(reuseRec, reuseReq)
	if reuseRec.Code != http.StatusUnauthorized {
		t.Fatalf("reuse status = %d, want 401", reuseRec.Code)
	}
	if !noHintCookie(t, reuseRec) {
		t.Fatal("a failed refresh must delete the session hint")
	}

	// logout → hint deleted
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logoutReq.AddCookie(refresh)
	logoutRec := httptest.NewRecorder()
	h.Logout(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204", logoutRec.Code)
	}
	if !noHintCookie(t, logoutRec) {
		t.Fatal("logout must delete the session hint")
	}
}

func TestRegisterSetsRefreshCookieAndMeReturnsUser(t *testing.T) {
	h := newTestHandler()

	rec := postJSON(h.Register, "/api/auth/register",
		`{"username":"Ada","email":"ada@example.com","password":"password123"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	if strings.Contains(body, "password") || strings.Contains(body, "argon2") {
		t.Fatalf("register response leaked credentials: %s", body)
	}

	var resp AuthResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.User.ID == 0 || resp.User.Email != "ada@example.com" {
		t.Fatalf("unexpected user: %+v", resp.User)
	}
	if resp.AccessToken == "" {
		t.Fatal("register response must include the access token")
	}
	if resp.ExpiresIn <= 0 {
		t.Fatal("register response must include a positive expires_in")
	}

	cookie := refreshCookie(t, rec)
	if !cookie.HttpOnly {
		t.Fatal("refresh cookie must be HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("refresh cookie must be SameSite=Lax")
	}
	if cookie.Path != "/api/auth" {
		t.Fatalf("refresh cookie path = %q, want /api/auth", cookie.Path)
	}
	if cookie.MaxAge <= 0 || cookie.Value == "" {
		t.Fatalf("unexpected refresh cookie: %+v", cookie)
	}

	// /api/auth/me requires Authorization: Bearer <access>
	me := h.RequireAuth(http.HandlerFunc(h.Me))
	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+resp.AccessToken)
	meRec := httptest.NewRecorder()
	me.ServeHTTP(meRec, meReq)

	if meRec.Code != http.StatusOK {
		t.Fatalf("me status = %d, body = %s", meRec.Code, meRec.Body.String())
	}
	var current User
	if err := json.Unmarshal(meRec.Body.Bytes(), &current); err != nil {
		t.Fatalf("decode me: %v", err)
	}
	if current.ID != resp.User.ID {
		t.Fatalf("me id = %d, want %d", current.ID, resp.User.ID)
	}
}

func TestRequireAuthRejectsMissingAndForgedBearer(t *testing.T) {
	h := newTestHandler()
	protected := h.RequireAuth(http.HandlerFunc(h.Me))

	// Missing Authorization header
	missing := httptest.NewRecorder()
	protected.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/api/auth/me", nil))
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("missing header status = %d, want 401", missing.Code)
	}

	// Forged Bearer
	forgedReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	forgedReq.Header.Set("Authorization", "Bearer not-a-real-jwt")
	forged := httptest.NewRecorder()
	protected.ServeHTTP(forged, forgedReq)
	if forged.Code != http.StatusUnauthorized {
		t.Fatalf("forged bearer status = %d, want 401", forged.Code)
	}

	// Refresh cookie is NOT accepted for protected endpoints
	cookieReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	cookieReq.AddCookie(&http.Cookie{Name: "refresh_token", Value: "anything"})
	cookie := httptest.NewRecorder()
	protected.ServeHTTP(cookie, cookieReq)
	if cookie.Code != http.StatusUnauthorized {
		t.Fatalf("cookie-only status = %d, want 401 (refresh is not auth)", cookie.Code)
	}
}

func TestRefreshRotatesCookieAndIssuesNewAccess(t *testing.T) {
	h := newTestHandler()

	register := postJSON(h.Register, "/api/auth/register",
		`{"username":"Ada","email":"ada@example.com","password":"password123"}`)
	if register.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", register.Code, register.Body.String())
	}
	cookie := refreshCookie(t, register)

	// Refresh: the cookie must be accepted and a new access token issued
	refreshReq := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	refreshReq.AddCookie(cookie)
	refreshRec := httptest.NewRecorder()
	h.Refresh(refreshRec, refreshReq)
	if refreshRec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, body = %s", refreshRec.Code, refreshRec.Body.String())
	}
	var resp AuthResponse
	if err := json.Unmarshal(refreshRec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode refresh response: %v", err)
	}
	if resp.AccessToken == "" {
		t.Fatal("refresh must return a new access token")
	}

	// The rotated cookie must differ from the original
	rotated := refreshCookie(t, refreshRec)
	if rotated.Value == cookie.Value {
		t.Fatal("refresh must rotate the cookie value")
	}

	// Reusing the old cookie must fail (rotation invalidated it)
	reuseReq := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	reuseReq.AddCookie(cookie)
	reuseRec := httptest.NewRecorder()
	h.Refresh(reuseRec, reuseReq)
	if reuseRec.Code != http.StatusUnauthorized {
		t.Fatalf("reuse status = %d, want 401", reuseRec.Code)
	}
}

func TestLoginReturnsNewTokensAndLogoutClearsCookie(t *testing.T) {
	h := newTestHandler()

	register := postJSON(h.Register, "/api/auth/register",
		`{"username":"Ada","email":"ada@example.com","password":"password123"}`)
	if register.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", register.Code, register.Body.String())
	}

	wrong := postJSON(h.Login, "/api/auth/login",
		`{"email":"ada@example.com","password":"wrong-password"}`)
	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong login status = %d, want 401", wrong.Code)
	}
	if strings.Contains(wrong.Body.String(), "ada@example.com") {
		t.Fatalf("login error leaked the email: %s", wrong.Body.String())
	}

	login := postJSON(h.Login, "/api/auth/login",
		`{"email":"ADA@EXAMPLE.COM","password":"password123"}`)
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", login.Code, login.Body.String())
	}
	cookie := refreshCookie(t, login)

	var loginResp AuthResponse
	if err := json.Unmarshal(login.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("decode login response: %v", err)
	}

	me := h.RequireAuth(http.HandlerFunc(h.Me))
	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+loginResp.AccessToken)
	meRec := httptest.NewRecorder()
	me.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("me after login status = %d", meRec.Code)
	}

	logoutReq := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logoutReq.AddCookie(cookie)
	logoutRec := httptest.NewRecorder()
	h.Logout(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204", logoutRec.Code)
	}
	cleared := refreshCookie(t, logoutRec)
	if cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Fatalf("logout cookie must delete the refresh token: %+v", cleared)
	}

	// After logout, the refresh cookie no longer works
	refreshReq := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	refreshReq.AddCookie(cookie)
	refreshRec := httptest.NewRecorder()
	h.Refresh(refreshRec, refreshReq)
	if refreshRec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout status = %d, want 401", refreshRec.Code)
	}
}

func TestAuthValidationErrorsUseHTTP400(t *testing.T) {
	h := newTestHandler()

	rec := postJSON(h.Register, "/api/auth/register",
		`{"username":"Ada","email":"ada@example.com","password":"short"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if payload["error"] != "password must be at least 8 characters" {
		t.Fatalf("error = %q", payload["error"])
	}

	unknown := postJSON(h.Register, "/api/auth/register",
		`{"username":"Ada","email":"ada@example.com","password":"password123","extra":true}`)
	if unknown.Code != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, want 400", unknown.Code)
	}
}
