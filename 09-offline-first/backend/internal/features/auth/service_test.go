package auth

import (
	"context"
	"strings"
	"testing"
	"time"

	"offline-first/internal/platform/apperr"
)

type fakeAccount struct {
	user         User
	passwordHash string
}

type fakeRefresh struct {
	userID      int64
	expiresAt   time.Time
	rotatedFrom []byte
}

// fakeRepo is an in-memory implementation of the repository interface:
// the service tests exercise validation, hashing and refresh rotation
// without a PostgreSQL server.
type fakeRepo struct {
	accounts      map[string]fakeAccount
	usersByID     map[int64]fakeAccount
	refreshTokens map[string]fakeRefresh
	nextID        int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		accounts:      make(map[string]fakeAccount),
		usersByID:     make(map[int64]fakeAccount),
		refreshTokens: make(map[string]fakeRefresh),
		nextID:        1,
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
	acc := fakeAccount{user: u, passwordHash: passwordHash}
	f.accounts[key] = acc
	f.usersByID[u.ID] = acc
	return u, nil
}

func (f *fakeRepo) UserByEmail(_ context.Context, email string) (User, string, error) {
	account, ok := f.accounts[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return User{}, "", apperr.NotFound("user not found")
	}
	return account.user, account.passwordHash, nil
}

func (f *fakeRepo) UserByID(_ context.Context, id int64) (User, error) {
	account, ok := f.usersByID[id]
	if !ok {
		return User{}, apperr.Unauthorized("user not found")
	}
	return account.user, nil
}

func (f *fakeRepo) CreateRefreshToken(_ context.Context, tokenHash []byte, userID int64, rotatedFrom []byte, expiresAt time.Time) error {
	f.refreshTokens[string(tokenHash)] = fakeRefresh{
		userID:      userID,
		expiresAt:   expiresAt,
		rotatedFrom: rotatedFrom,
	}
	return nil
}

func (f *fakeRepo) FindRefreshToken(_ context.Context, tokenHash []byte) (User, error) {
	refresh, ok := f.refreshTokens[string(tokenHash)]
	if !ok || !refresh.expiresAt.After(time.Now()) {
		return User{}, apperr.NotFound("refresh token not found")
	}
	account, ok := f.usersByID[refresh.userID]
	if !ok {
		return User{}, apperr.NotFound("refresh token not found")
	}
	return account.user, nil
}

func (f *fakeRepo) RotateRefreshToken(_ context.Context, presentedHash, newHash []byte, userID int64, expiresAt time.Time) error {
	if _, ok := f.refreshTokens[string(presentedHash)]; !ok {
		return ErrTokenReuse
	}
	delete(f.refreshTokens, string(presentedHash))
	f.refreshTokens[string(newHash)] = fakeRefresh{
		userID:      userID,
		expiresAt:   expiresAt,
		rotatedFrom: presentedHash,
	}
	return nil
}

func (f *fakeRepo) DeleteRefreshToken(_ context.Context, tokenHash []byte) error {
	delete(f.refreshTokens, string(tokenHash))
	return nil
}

func (f *fakeRepo) DeleteExpiredRefreshTokens(_ context.Context) error {
	for key, refresh := range f.refreshTokens {
		if !refresh.expiresAt.After(time.Now()) {
			delete(f.refreshTokens, key)
		}
	}
	return nil
}

func newTestService() (*Service, *fakeRepo) {
	repo := newFakeRepo()
	return NewService(repo, Config{
		AccessSecret:  testAccessSecret,
		AccessTTL:     time.Hour,
		RefreshSecret: testRefreshSecret,
		RefreshTTL:    time.Hour,
	}), repo
}

func TestRegisterCreatesHashAndIssuesTokens(t *testing.T) {
	svc, repo := newTestService()

	resp, refresh, err := svc.Register(context.Background(), RegisterInput{
		Username: "  Ada Lovelace  ",
		Email:    "  ADA@Example.COM ",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if resp.User.Username != "Ada Lovelace" {
		t.Fatalf("username = %q, want trimmed", resp.User.Username)
	}
	if resp.User.Email != "ada@example.com" {
		t.Fatalf("email = %q, want normalized", resp.User.Email)
	}
	if resp.User.ID == 0 || resp.User.CreatedAt.IsZero() {
		t.Fatal("user must have an id and created_at")
	}
	if resp.AccessToken == "" {
		t.Fatal("register must issue an access token")
	}
	if resp.ExpiresIn <= 0 {
		t.Fatal("register must report a positive expires_in")
	}
	if refresh.Token == "" || !refresh.ExpiresAt.After(time.Now()) {
		t.Fatal("register must issue a refresh token that expires in the future")
	}
	if len(refresh.Hash) != 32 {
		t.Fatalf("refresh hash length = %d, want 32", len(refresh.Hash))
	}

	stored := repo.accounts["ada@example.com"]
	if stored.passwordHash == "" || strings.Contains(stored.passwordHash, "password123") {
		t.Fatal("password must be stored only as a hash")
	}
	if !strings.HasPrefix(stored.passwordHash, "$argon2id$") {
		t.Fatalf("unexpected password hash %q", stored.passwordHash)
	}

	authenticated, err := svc.Authenticate(context.Background(), resp.AccessToken)
	if err != nil {
		t.Fatalf("Authenticate after register: %v", err)
	}
	if authenticated.ID != resp.User.ID {
		t.Fatalf("authenticated user = %d, want %d", authenticated.ID, resp.User.ID)
	}
}

func TestLoginIssuesNewAccessAndRefresh(t *testing.T) {
	svc, _ := newTestService()

	if _, _, err := svc.Register(context.Background(), RegisterInput{
		Username: "Ada",
		Email:    "ada@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	resp, refresh, err := svc.Login(context.Background(), LoginInput{
		Email:    "ADA@EXAMPLE.COM",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if resp.User.Email != "ada@example.com" {
		t.Fatalf("login returned %q", resp.User.Email)
	}
	if resp.AccessToken == "" || refresh.Token == "" {
		t.Fatal("login must issue both access and refresh tokens")
	}
	if _, err := svc.Authenticate(context.Background(), resp.AccessToken); err != nil {
		t.Fatalf("Authenticate after login: %v", err)
	}
}

func TestRefreshRotatesTokenAndIssuesNewAccess(t *testing.T) {
	svc, _ := newTestService()

	if _, refresh, err := svc.Register(context.Background(), RegisterInput{
		Username: "Ada",
		Email:    "ada@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Register: %v", err)
	} else if err != nil {
		t.Fatalf("Register refresh: %v", err)
	} else {
		// Use the refresh token from the closure below.
		_ = refresh
	}

	// Re-register to get a refresh token we can use:
	_, refresh, _ := svc.Register(context.Background(), RegisterInput{
		Username: "Ada2",
		Email:    "ada2@example.com",
		Password: "password123",
	})

	resp, newRefresh, err := svc.Refresh(context.Background(), refresh.Token)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if resp.AccessToken == "" {
		t.Fatal("refresh must issue a new access token")
	}
	if newRefresh.Token == refresh.Token {
		t.Fatal("refresh must rotate the refresh token (new value expected)")
	}
	if _, err := svc.Authenticate(context.Background(), resp.AccessToken); err != nil {
		t.Fatalf("Authenticate after refresh: %v", err)
	}

	// Reusing the old refresh token must fail (rotation invalidated it).
	if _, _, err := svc.Refresh(context.Background(), refresh.Token); apperr.KindOf(err) != apperr.KindUnauthorized {
		t.Fatalf("reusing old refresh must return 401, got %v", err)
	}
}

func TestRefreshRejectsForgedCookie(t *testing.T) {
	svc, _ := newTestService()
	if _, _, err := svc.Refresh(context.Background(), "not-a-signed-token"); apperr.KindOf(err) != apperr.KindUnauthorized {
		t.Fatalf("forged refresh must return 401, got %v", err)
	}
}

func TestLogoutInvalidatesRefreshToken(t *testing.T) {
	svc, _ := newTestService()

	if _, _, err := svc.Register(context.Background(), RegisterInput{
		Username: "Ada",
		Email:    "ada@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	_, refresh, err := svc.Login(context.Background(), LoginInput{
		Email:    "ada@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	if err := svc.Logout(context.Background(), refresh.Token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, _, err := svc.Refresh(context.Background(), refresh.Token); apperr.KindOf(err) != apperr.KindUnauthorized {
		t.Fatalf("refresh after logout must be 401, got %v", err)
	}
	if err := svc.Logout(context.Background(), "not-a-signed-token"); err != nil {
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
