package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mssgr/internal/auth/domain"
	"time"

	"github.com/redis/go-redis/v9"
)

type SessionsRepository struct {
	client *redis.Client
}

func NewSessionsRepository(client *redis.Client) *SessionsRepository {
	return &SessionsRepository{client: client}
}

func sessionKey(token string) string {
	return "refresh_session:" + token
}

func (s *SessionsRepository) SaveSession(ctx context.Context, token string, session *domain.RefreshSession) error {
	const op = "repository.redis.SaveSession"
	ttl := time.Until(session.ExpiresAt)
	if ttl <= 0 {
		return domain.ErrSessionExpired
	}
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	if err = s.client.Set(ctx, sessionKey(token), data, ttl).Err(); err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	return nil
}
func (s *SessionsRepository) GetSession(ctx context.Context, token string) (*domain.RefreshSession, error) {
	const op = "repository.redis.GetSession"
	data, err := s.client.Get(ctx, sessionKey(token)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, domain.ErrSessionExpired
		}
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	var session domain.RefreshSession
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return &session, nil
}

func (s *SessionsRepository) DeleteSession(ctx context.Context, token string) error {
	const op = "repository.redis.DeleteSession"
	if err := s.client.Del(ctx, sessionKey(token)).Err(); err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	return nil
}
