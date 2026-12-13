package service

import (
	"context"
	"fmt"
	"mssgr/internal/auth/domain"
	"time"

	"github.com/google/uuid"
)

type UserRepository interface {
	CreateUser(ctx context.Context, user *domain.User) error
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
}

type SessionsRepository interface {
	SaveSession(ctx context.Context, token string, session *domain.RefreshSession) error
	DeleteSession(ctx context.Context, token string) error
	GetSession(ctx context.Context, token string) (*domain.RefreshSession, error)
}

type PasswordHasher interface {
	HashPassword(password string) (string, error)
	ComparePassword(hashedPassword string, password string) error
}

type TokenManager interface {
	GenerateAccessToken(userID uuid.UUID) (string, error)
}

type AuthService struct {
	userRepository     UserRepository
	sessionsRepository SessionsRepository
	passwordHasher     PasswordHasher
	tokenManager       TokenManager
	refreshTTL         time.Duration
}

func NewAuthService(
	userRepository UserRepository,
	sessionsRepository SessionsRepository,
	passwordHasher PasswordHasher,
	tokenManager TokenManager,
	refreshTTL time.Duration) *AuthService {
	return &AuthService{
		userRepository:     userRepository,
		sessionsRepository: sessionsRepository,
		passwordHasher:     passwordHasher,
		tokenManager:       tokenManager,
		refreshTTL:         refreshTTL,
	}
}

func (s *AuthService) issueTokenPair(ctx context.Context, userID uuid.UUID) (*domain.TokenPair, error) {
	const op = "service.AuthService.issueTokenPair"
	accessToken, err := s.tokenManager.GenerateAccessToken(userID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	refreshToken := uuid.NewString()
	refreshSession := &domain.RefreshSession{UserID: userID, ExpiresAt: time.Now().Add(s.refreshTTL)}
	err = s.sessionsRepository.SaveSession(ctx, refreshToken, refreshSession)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return &domain.TokenPair{AccessToken: accessToken, RefreshToken: refreshToken}, nil
}

func (s *AuthService) Register(ctx context.Context, email string, password string) (*domain.TokenPair, error) {
	const op = "service.AuthService.Register"
	passwordHash, err := s.passwordHasher.HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	user := &domain.User{
		ID:           uuid.New(),
		Email:        email,
		PasswordHash: passwordHash,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}
	err = s.userRepository.CreateUser(ctx, user)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	tokenPair, err := s.issueTokenPair(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return tokenPair, nil
}
func (s *AuthService) Login(ctx context.Context, email, password string) (*domain.TokenPair, error) {
	const op = "service.AuthService.Login"
	user, err := s.userRepository.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	err = s.passwordHasher.ComparePassword(user.PasswordHash, password)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, domain.ErrInvalidCredentials)
	}
	tokenPair, err := s.issueTokenPair(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return tokenPair, nil
}

func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	const op = "service.AuthService.Logout"
	err := s.sessionsRepository.DeleteSession(ctx, refreshToken)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	return nil
}

func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (*domain.TokenPair, error) {
	const op = "service.AuthService.Refresh"
	session, err := s.sessionsRepository.GetSession(ctx, refreshToken)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	if time.Now().After(session.ExpiresAt) {
		_ = s.sessionsRepository.DeleteSession(ctx, refreshToken)
		return nil, fmt.Errorf("op: %s, %w", op, domain.ErrSessionExpired)
	}
	if err := s.sessionsRepository.DeleteSession(ctx, refreshToken); err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	user, err := s.userRepository.GetUserByID(ctx, session.UserID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	tokenPair, err := s.issueTokenPair(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return tokenPair, nil
}
