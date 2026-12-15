package service

import (
	"context"
	"errors"
	"mssgr/internal/auth/domain"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type mockUserRepository struct {
	createUserFn     func(ctx context.Context, user *domain.User) error
	getUserByEmailFn func(ctx context.Context, email string) (*domain.User, error)
	getUserByIDFn    func(ctx context.Context, id uuid.UUID) (*domain.User, error)
}

func (m *mockUserRepository) CreateUser(ctx context.Context, user *domain.User) error {
	if m.createUserFn == nil {
		panic("unexpected call to CreateUser")
	}
	return m.createUserFn(ctx, user)
}

func (m *mockUserRepository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	if m.getUserByEmailFn == nil {
		panic("unexpected call to GetUserByEmail")
	}
	return m.getUserByEmailFn(ctx, email)
}

func (m *mockUserRepository) GetUserByID(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	if m.getUserByIDFn == nil {
		panic("unexpected call to GetUserByID")
	}
	return m.getUserByIDFn(ctx, userID)
}

//----------------------------------------------------------------------------------------------------

type mockSessionsRepository struct {
	saveSessionFn   func(ctx context.Context, token string, session *domain.RefreshSession) error
	getSessionFn    func(ctx context.Context, token string) (*domain.RefreshSession, error)
	deleteSessionFn func(ctx context.Context, token string) error
}

func (m *mockSessionsRepository) SaveSession(ctx context.Context, token string, session *domain.RefreshSession) error {
	if m.saveSessionFn == nil {
		panic("unexpected call to SaveSession")
	}
	return m.saveSessionFn(ctx, token, session)
}

func (m *mockSessionsRepository) GetSession(ctx context.Context, token string) (*domain.RefreshSession, error) {
	if m.getSessionFn == nil {
		panic("unexpected call to GetSession")
	}
	return m.getSessionFn(ctx, token)
}

func (m *mockSessionsRepository) DeleteSession(ctx context.Context, token string) error {
	if m.deleteSessionFn == nil {
		panic("unexpected call to DeleteSession")
	}
	return m.deleteSessionFn(ctx, token)
}

//----------------------------------------------------------------------------------------------------

type mockPasswordHasher struct {
	hashPasswordFn    func(password string) (string, error)
	comparePasswordFn func(hashedPassword string, password string) error
}

func (m *mockPasswordHasher) HashPassword(password string) (string, error) {
	if m.hashPasswordFn == nil {
		panic("unexpected call to HashPassword")
	}
	return m.hashPasswordFn(password)
}

func (m *mockPasswordHasher) ComparePassword(hashedPassword string, password string) error {
	if m.comparePasswordFn == nil {
		panic("unexpected call to ComparePassword")
	}
	return m.comparePasswordFn(hashedPassword, password)
}

//----------------------------------------------------------------------------------------------------

type mockTokenManager struct {
	generateAccessTokenFn func(userID uuid.UUID) (string, error)
}

func (m *mockTokenManager) GenerateAccessToken(userID uuid.UUID) (string, error) {
	if m.generateAccessTokenFn == nil {
		panic("unexpected call to GenerateAccessToken")
	}
	return m.generateAccessTokenFn(userID)
}
func TestAuthService_Register(t *testing.T) {
	testCases := []struct {
		name       string
		email      string
		password   string
		setupMocks func(u *mockUserRepository, s *mockSessionsRepository, h *mockPasswordHasher, tm *mockTokenManager)
		wantErr    error
		wantAnyErr bool
	}{
		{
			name:     "success",
			email:    "test@example.com",
			password: "secretPassword123",
			setupMocks: func(u *mockUserRepository, s *mockSessionsRepository, h *mockPasswordHasher, tm *mockTokenManager) {
				h.hashPasswordFn = func(_ string) (string, error) {
					return "hashed_secret", nil
				}
				u.createUserFn = func(_ context.Context, user *domain.User) error {
					require.Equal(t, "test@example.com", user.Email)
					require.Equal(t, "hashed_secret", user.PasswordHash)
					return nil
				}
				tm.generateAccessTokenFn = func(_ uuid.UUID) (string, error) {
					return "access-token", nil
				}
				s.saveSessionFn = func(_ context.Context, token string, _ *domain.RefreshSession) error {
					require.NotEmpty(t, token)
					return nil
				}
			},
		},
		{
			name:     "user already exists",
			email:    "exists@example.com",
			password: "secretPassword123",
			setupMocks: func(u *mockUserRepository, _ *mockSessionsRepository, h *mockPasswordHasher, _ *mockTokenManager) {
				h.hashPasswordFn = func(_ string) (string, error) {
					return "hashed_secret", nil
				}
				u.createUserFn = func(_ context.Context, _ *domain.User) error {
					return domain.ErrUserAlreadyExists
				}

			},
			wantErr: domain.ErrUserAlreadyExists,
		},
		{
			name:     "hash password error",
			email:    "test@example.com",
			password: "secretPassword123",
			setupMocks: func(_ *mockUserRepository, _ *mockSessionsRepository, h *mockPasswordHasher, _ *mockTokenManager) {
				h.hashPasswordFn = func(_ string) (string, error) {
					return "", errors.New("hash failed")
				}
			},
			wantAnyErr: true,
		},
		{
			name:     "save session error",
			email:    "test@example.com",
			password: "secretPassword123",
			setupMocks: func(u *mockUserRepository, s *mockSessionsRepository, h *mockPasswordHasher, tm *mockTokenManager) {
				h.hashPasswordFn = func(_ string) (string, error) {
					return "hashed_secret", nil
				}
				u.createUserFn = func(_ context.Context, _ *domain.User) error {
					return nil
				}
				tm.generateAccessTokenFn = func(_ uuid.UUID) (string, error) {
					return "access-token", nil
				}
				s.saveSessionFn = func(_ context.Context, _ string, _ *domain.RefreshSession) error {
					return errors.New("redis down")
				}
			},
			wantAnyErr: true,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			u := &mockUserRepository{}
			s := &mockSessionsRepository{}
			h := &mockPasswordHasher{}
			tm := &mockTokenManager{}

			tc.setupMocks(u, s, h, tm)

			svc := NewAuthService(u, s, h, tm, 24*time.Hour)
			tokenPair, err := svc.Register(context.Background(), tc.email, tc.password)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, tokenPair)
				return
			}
			if tc.wantAnyErr {
				require.Error(t, err)
				require.Nil(t, tokenPair)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "access-token", tokenPair.AccessToken)
			require.NotEmpty(t, tokenPair.RefreshToken)
		})
	}
}
func TestAuthService_Login(t *testing.T) {
	testCases := []struct {
		name       string
		email      string
		password   string
		setupMocks func(u *mockUserRepository, s *mockSessionsRepository, h *mockPasswordHasher, tm *mockTokenManager)
		wantErr    error
		wantAnyErr bool
	}{
		{
			name:     "success",
			email:    "test@example.com",
			password: "secretPassword123",
			setupMocks: func(u *mockUserRepository, s *mockSessionsRepository, h *mockPasswordHasher, tm *mockTokenManager) {
				u.getUserByEmailFn = func(_ context.Context, _ string) (*domain.User, error) {
					return &domain.User{ID: uuid.New(), Email: "test@example.com", PasswordHash: "hashed_secret", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}, nil
				}
				h.comparePasswordFn = func(_ string, _ string) error {
					return nil
				}
				tm.generateAccessTokenFn = func(_ uuid.UUID) (string, error) {
					return "access-token", nil
				}
				s.saveSessionFn = func(_ context.Context, token string, _ *domain.RefreshSession) error {
					require.NotEmpty(t, token)
					return nil
				}
			},
		},
		{
			name:     "invalid password",
			email:    "test@example.com",
			password: "secretPassword123",
			setupMocks: func(u *mockUserRepository, _ *mockSessionsRepository, h *mockPasswordHasher, _ *mockTokenManager) {
				u.getUserByEmailFn = func(_ context.Context, _ string) (*domain.User, error) {
					return &domain.User{ID: uuid.New(), Email: "test@example.com", PasswordHash: "hashed_secret", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}, nil
				}
				h.comparePasswordFn = func(_ string, _ string) error {
					return errors.New("wrong password")
				}
			},
			wantAnyErr: true,
		},
		{
			name:     "get user error",
			email:    "test@example.com",
			password: "secretPassword123",
			setupMocks: func(u *mockUserRepository, _ *mockSessionsRepository, _ *mockPasswordHasher, _ *mockTokenManager) {
				u.getUserByEmailFn = func(_ context.Context, _ string) (*domain.User, error) {
					return nil, errors.New("db error")
				}
			},
			wantAnyErr: true,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			u := &mockUserRepository{}
			s := &mockSessionsRepository{}
			h := &mockPasswordHasher{}
			tm := &mockTokenManager{}

			tc.setupMocks(u, s, h, tm)

			svc := NewAuthService(u, s, h, tm, 24*time.Hour)
			tokenPair, err := svc.Login(context.Background(), tc.email, tc.password)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, tokenPair)
				return
			}
			if tc.wantAnyErr {
				require.Error(t, err)
				require.Nil(t, tokenPair)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "access-token", tokenPair.AccessToken)
			require.NotEmpty(t, tokenPair.RefreshToken)
		})
	}
}

func TestAuthService_Refresh(t *testing.T) {
	userID := uuid.New()
	testCases := []struct {
		name         string
		refreshToken string
		setupMocks   func(u *mockUserRepository, s *mockSessionsRepository, h *mockPasswordHasher, tm *mockTokenManager)
		wantErr      error
		wantAnyErr   bool
	}{
		{
			name:         "success",
			refreshToken: "refresh-token",
			setupMocks: func(u *mockUserRepository, s *mockSessionsRepository, _ *mockPasswordHasher, tm *mockTokenManager) {
				s.getSessionFn = func(_ context.Context, _ string) (*domain.RefreshSession, error) {
					return &domain.RefreshSession{UserID: userID, ExpiresAt: time.Now().Add(time.Hour)}, nil
				}
				s.deleteSessionFn = func(_ context.Context, _ string) error {
					return nil
				}
				u.getUserByIDFn = func(_ context.Context, userID uuid.UUID) (*domain.User, error) {
					return &domain.User{ID: userID, Email: "test@example.com", PasswordHash: "hashed_secret", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}, nil
				}
				tm.generateAccessTokenFn = func(_ uuid.UUID) (string, error) {
					return "access-token", nil
				}
				s.saveSessionFn = func(_ context.Context, refreshToken string, _ *domain.RefreshSession) error {
					require.NotEqual(t, "refresh-token", refreshToken)
					return nil
				}
			},
		},
		{
			name:         "session expired",
			refreshToken: "refresh-token",
			setupMocks: func(_ *mockUserRepository, s *mockSessionsRepository, _ *mockPasswordHasher, _ *mockTokenManager) {
				s.getSessionFn = func(_ context.Context, _ string) (*domain.RefreshSession, error) {
					return &domain.RefreshSession{UserID: userID, ExpiresAt: time.Now().Add(-time.Minute)}, nil
				}
				s.deleteSessionFn = func(_ context.Context, _ string) error {
					return nil
				}
			},
			wantErr: domain.ErrSessionExpired,
		},
		{
			name:         "get session error",
			refreshToken: "refresh-token",
			setupMocks: func(_ *mockUserRepository, s *mockSessionsRepository, _ *mockPasswordHasher, _ *mockTokenManager) {
				s.getSessionFn = func(_ context.Context, _ string) (*domain.RefreshSession, error) {
					return nil, errors.New("redis down")
				}
			},
			wantAnyErr: true,
		},
		{
			name:         "get user error",
			refreshToken: "refresh-token",
			setupMocks: func(u *mockUserRepository, s *mockSessionsRepository, _ *mockPasswordHasher, _ *mockTokenManager) {
				s.getSessionFn = func(_ context.Context, _ string) (*domain.RefreshSession, error) {
					return &domain.RefreshSession{UserID: userID, ExpiresAt: time.Now().Add(time.Hour)}, nil
				}
				u.getUserByIDFn = func(_ context.Context, _ uuid.UUID) (*domain.User, error) {
					return nil, errors.New("db down")
				}
			},
			wantAnyErr: true,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			u := &mockUserRepository{}
			s := &mockSessionsRepository{}
			h := &mockPasswordHasher{}
			tm := &mockTokenManager{}

			tc.setupMocks(u, s, h, tm)

			svc := NewAuthService(u, s, h, tm, 24*time.Hour)
			tokenPair, err := svc.Refresh(t.Context(), tc.refreshToken)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, tokenPair)
				return
			}
			if tc.wantAnyErr {
				require.Error(t, err)
				require.Nil(t, tokenPair)
				return
			}
			require.NotEqual(t, tc.refreshToken, tokenPair.RefreshToken)
			require.NoError(t, err)
			require.Equal(t, "access-token", tokenPair.AccessToken)
			require.NotEmpty(t, tokenPair.RefreshToken)
		})
	}
}
func TestAuthService_Logout(t *testing.T) {
	testCases := []struct {
		name         string
		refreshToken string
		setupMocks   func(u *mockUserRepository, s *mockSessionsRepository, h *mockPasswordHasher, tm *mockTokenManager)
		wantErr      error
		wantAnyErr   bool
	}{
		{
			name:         "success",
			refreshToken: "refresh-token",
			setupMocks: func(_ *mockUserRepository, s *mockSessionsRepository, _ *mockPasswordHasher, _ *mockTokenManager) {
				s.deleteSessionFn = func(_ context.Context, _ string) error {
					return nil
				}
			},
		},
		{
			name:         "delete session error",
			refreshToken: "refresh-token",
			setupMocks: func(_ *mockUserRepository, s *mockSessionsRepository, _ *mockPasswordHasher, _ *mockTokenManager) {
				s.deleteSessionFn = func(_ context.Context, _ string) error {
					return errors.New("redis down")
				}
			},
			wantAnyErr: true,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			u := &mockUserRepository{}
			s := &mockSessionsRepository{}
			h := &mockPasswordHasher{}
			tm := &mockTokenManager{}

			tc.setupMocks(u, s, h, tm)

			svc := NewAuthService(u, s, h, tm, 24*time.Hour)
			err := svc.Logout(t.Context(), tc.refreshToken)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			if tc.wantAnyErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}
