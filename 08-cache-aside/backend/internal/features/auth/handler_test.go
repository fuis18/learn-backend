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
		Secret:     testSecret,
		TTL:        time.Hour,
		CookieName: "session",
	})
}

func postJSON(h http.HandlerFunc, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == "session" {
			return cookie
		}
	}
	t.Fatal("response did not set the session cookie")
	return nil
}

func TestRegisterSetsSessionCookieAndMeReturnsUser(t *testing.T) {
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

	var created User
	if err := json.Unmarshal([]byte(body), &created); err != nil {
		t.Fatalf("decode user: %v", err)
	}
	if created.ID == 0 || created.Email != "ada@example.com" {
		t.Fatalf("unexpected user: %+v", created)
	}

	cookie := sessionCookie(t, rec)
	if !cookie.HttpOnly {
		t.Fatal("session cookie must be HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("session cookie must be SameSite=Lax")
	}
	if cookie.Path != "/" || cookie.MaxAge <= 0 || cookie.Value == "" {
		t.Fatalf("unexpected session cookie: %+v", cookie)
	}

	me := h.RequireAuth(http.HandlerFunc(h.Me))
	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.AddCookie(cookie)
	meRec := httptest.NewRecorder()
	me.ServeHTTP(meRec, meReq)

	if meRec.Code != http.StatusOK {
		t.Fatalf("me status = %d, body = %s", meRec.Code, meRec.Body.String())
	}
	var current User
	if err := json.Unmarshal(meRec.Body.Bytes(), &current); err != nil {
		t.Fatalf("decode me: %v", err)
	}
	if current.ID != created.ID {
		t.Fatalf("me id = %d, want %d", current.ID, created.ID)
	}
}

func TestRequireAuthRejectsMissingAndForgedCookies(t *testing.T) {
	h := newTestHandler()
	protected := h.RequireAuth(http.HandlerFunc(h.Me))

	missing := httptest.NewRecorder()
	protected.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/api/auth/me", nil))
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("missing cookie status = %d, want 401", missing.Code)
	}

	forgedReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	forgedReq.AddCookie(&http.Cookie{Name: "session", Value: "forged.token"})
	forged := httptest.NewRecorder()
	protected.ServeHTTP(forged, forgedReq)
	if forged.Code != http.StatusUnauthorized {
		t.Fatalf("forged cookie status = %d, want 401", forged.Code)
	}
}

func TestLoginReturnsNewSessionAndLogoutClearsIt(t *testing.T) {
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
	cookie := sessionCookie(t, login)

	me := h.RequireAuth(http.HandlerFunc(h.Me))
	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.AddCookie(cookie)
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
	cleared := sessionCookie(t, logoutRec)
	if cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Fatalf("logout cookie must delete the session: %+v", cleared)
	}

	after := httptest.NewRecorder()
	me.ServeHTTP(after, meReq)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("me after logout status = %d, want 401", after.Code)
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
