package auth

import (
	"context"
	"strings"
	"testing"
	"time"

	"auth/internal/platform/apperr"
)

type fakeAccount struct {
	user         User
	passwordHash string
}

type fakeSession struct {
	userID    int64
	expiresAt time.Time
}

// fakeRepo is an in-memory implementation of the repository interface: the
// service tests exercise validation, hashing and session rules without a
// PostgreSQL server.
type fakeRepo struct {
	accounts map[string]fakeAccount
	sessions map[string]fakeSession
	nextID   int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		accounts: make(map[string]fakeAccount),
		sessions: make(map[string]fakeSession),
		nextID:   1,
	}
}

func (f *fakeRepo) EmailTaken(_ context.Context, email string) (bool, error) {
	_, ok := f.accounts[strings.ToLower(strings.TrimSpace(email))]
	return ok, nil
}

func (f *fakeRepo) CreateUser(_ context.Context, username, email, passwordHash string) (User, error) {
	key := strings.ToLower(email)
	if _, ok := f.accounts[key]; ok {
		return User{}, apperr.Conflict("email already registered")
	}
	u := User{
		ID:        f.nextID,
		Username:  username,
		Email:     email,
		CreatedAt: time.Now().UTC(),
	}
	f.nextID++
	f.accounts[key] = fakeAccount{user: u, passwordHash: passwordHash}
	return u, nil
}

func (f *fakeRepo) UserByEmail(_ context.Context, email string) (User, string, error) {
	account, ok := f.accounts[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return User{}, "", apperr.NotFound("user not found")
	}
	return account.user, account.passwordHash, nil
}

func (f *fakeRepo) CreateSession(_ context.Context, tokenHash []byte, userID int64, expiresAt time.Time) error {
	f.sessions[string(tokenHash)] = fakeSession{userID: userID, expiresAt: expiresAt}
	return nil
}

func (f *fakeRepo) UserBySession(_ context.Context, tokenHash []byte) (User, error) {
	session, ok := f.sessions[string(tokenHash)]
	if !ok || !session.expiresAt.After(time.Now()) {
		return User{}, apperr.Unauthorized("invalid or expired session")
	}
	for _, account := range f.accounts {
		if account.user.ID == session.userID {
			return account.user, nil
		}
	}
	return User{}, apperr.Unauthorized("invalid or expired session")
}

func (f *fakeRepo) DeleteSession(_ context.Context, tokenHash []byte) error {
	delete(f.sessions, string(tokenHash))
	return nil
}

func (f *fakeRepo) DeleteExpiredSessions(_ context.Context) error {
	for key, session := range f.sessions {
		if !session.expiresAt.After(time.Now()) {
			delete(f.sessions, key)
		}
	}
	return nil
}

func newTestService() (*Service, *fakeRepo) {
	repo := newFakeRepo()
	return NewService(repo, Config{
		TTL:        time.Hour,
		CookieName: "session",
	}), repo
}

func TestRegisterNormalizesCreatesHashAndSession(t *testing.T) {
	svc, repo := newTestService()

	u, session, err := svc.Register(context.Background(), RegisterInput{
		Username: "  Ada Lovelace  ",
		Email:    "  ADA@Example.COM ",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if u.Username != "Ada Lovelace" {
		t.Fatalf("username = %q, want trimmed", u.Username)
	}
	if u.Email != "ada@example.com" {
		t.Fatalf("email = %q, want normalized", u.Email)
	}
	if u.ID == 0 || u.CreatedAt.IsZero() {
		t.Fatal("user must have an id and created_at")
	}
	if session.Token == "" || !session.ExpiresAt.After(time.Now()) {
		t.Fatal("register must open a valid session")
	}

	stored := repo.accounts["ada@example.com"]
	if stored.passwordHash == "" || strings.Contains(stored.passwordHash, "password123") {
		t.Fatal("password must be stored only as a hash")
	}
	if !strings.HasPrefix(stored.passwordHash, "$argon2id$") {
		t.Fatalf("unexpected password hash %q", stored.passwordHash)
	}

	authenticated, err := svc.Authenticate(context.Background(), session.Token)
	if err != nil {
		t.Fatalf("Authenticate after register: %v", err)
	}
	if authenticated.ID != u.ID {
		t.Fatalf("authenticated user = %d, want %d", authenticated.ID, u.ID)
	}
}

func TestLoginLogoutAndSessionExpiry(t *testing.T) {
	svc, repo := newTestService()

	if _, _, err := svc.Register(context.Background(), RegisterInput{
		Username: "Ada",
		Email:    "ada@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	u, session, err := svc.Login(context.Background(), LoginInput{
		Email:    "ADA@EXAMPLE.COM",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if u.Email != "ada@example.com" {
		t.Fatalf("login returned %q", u.Email)
	}
	if _, err := svc.Authenticate(context.Background(), session.Token); err != nil {
		t.Fatalf("Authenticate after login: %v", err)
	}

	// Phase 7 has no cookie signature: the database is the session authority,
	// so expiring the row behind the token is enough to force a 401.
	repo.sessions[string(hashSessionToken(session.Token))] = fakeSession{
		userID:    u.ID,
		expiresAt: time.Now().Add(-time.Minute),
	}
	if _, err := svc.Authenticate(context.Background(), session.Token); apperr.KindOf(err) != apperr.KindUnauthorized {
		t.Fatalf("expired session error = %v, want unauthorized", err)
	}
}

func TestLogoutInvalidatesSession(t *testing.T) {
	svc, _ := newTestService()

	if _, _, err := svc.Register(context.Background(), RegisterInput{
		Username: "Ada",
		Email:    "ada@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	_, session, err := svc.Login(context.Background(), LoginInput{
		Email:    "ada@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	if err := svc.Logout(context.Background(), session.Token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.Authenticate(context.Background(), session.Token); apperr.KindOf(err) != apperr.KindUnauthorized {
		t.Fatalf("session still valid after logout: %v", err)
	}
	if err := svc.Logout(context.Background(), "not-a-real-opaque-token"); err != nil {
		t.Fatalf("logout with forged cookie must be idempotent: %v", err)
	}
	if err := svc.Logout(context.Background(), ""); err != nil {
		t.Fatalf("logout without cookie must be idempotent: %v", err)
	}
}

func TestLoginRejectsInvalidCredentials(t *testing.T) {
	svc, _ := newTestService()

	if _, _, err := svc.Register(context.Background(), RegisterInput{
		Username: "Ada",
		Email:    "ada@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	cases := []LoginInput{
		{Email: "ada@example.com", Password: "wrong-password"},
		{Email: "nobody@example.com", Password: "password123"},
	}
	for _, in := range cases {
		_, _, err := svc.Login(context.Background(), in)
		if apperr.KindOf(err) != apperr.KindUnauthorized {
			t.Fatalf("Login(%q) = %v, want unauthorized", in.Email, err)
		}
		if err.Error() != "invalid email or password" {
			t.Fatalf("Login(%q) error = %q, want generic message", in.Email, err.Error())
		}
	}

	if _, _, err := svc.Login(context.Background(), LoginInput{}); apperr.KindOf(err) != apperr.KindInvalid {
		t.Fatalf("empty login error = %v, want invalid", err)
	}
}

func TestRegisterValidation(t *testing.T) {
	cases := []struct {
		name string
		in   RegisterInput
		msg  string
	}{
		{
			name: "missing username",
			in:   RegisterInput{Email: "ada@example.com", Password: "password123"},
			msg:  "username is required",
		},
		{
			name: "long username",
			in:   RegisterInput{Username: strings.Repeat("a", 81), Email: "ada@example.com", Password: "password123"},
			msg:  "username must be at most 80 characters",
		},
		{
			name: "missing email",
			in:   RegisterInput{Username: "Ada", Password: "password123"},
			msg:  "email is required",
		},
		{
			name: "invalid email",
			in:   RegisterInput{Username: "Ada", Email: "not-an-email", Password: "password123"},
			msg:  "email must be a valid address",
		},
		{
			name: "short password",
			in:   RegisterInput{Username: "Ada", Email: "ada@example.com", Password: "short"},
			msg:  "password must be at least 8 characters",
		},
		{
			name: "long password",
			in:   RegisterInput{Username: "Ada", Email: "ada@example.com", Password: strings.Repeat("x", 129)},
			msg:  "password must be at most 128 characters",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService()
			_, _, err := svc.Register(context.Background(), tc.in)
			if apperr.KindOf(err) != apperr.KindInvalid {
				t.Fatalf("error = %v, want invalid", err)
			}
			if err.Error() != tc.msg {
				t.Fatalf("message = %q, want %q", err.Error(), tc.msg)
			}
		})
	}
}

func TestRegisterRejectsDuplicateEmailCaseInsensitively(t *testing.T) {
	svc, _ := newTestService()

	if _, _, err := svc.Register(context.Background(), RegisterInput{
		Username: "Ada",
		Email:    "ada@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("first Register: %v", err)
	}

	_, _, err := svc.Register(context.Background(), RegisterInput{
		Username: "Another Ada",
		Email:    "ADA@example.com",
		Password: "password123",
	})
	if apperr.KindOf(err) != apperr.KindConflict {
		t.Fatalf("error = %v, want conflict", err)
	}
	if err.Error() != "email already registered" {
		t.Fatalf("message = %q", err.Error())
	}
}
