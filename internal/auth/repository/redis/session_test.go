package redis

import (
	"mssgr/internal/auth/domain"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionRepository(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		assert.NoError(t, client.Close())
	})
	repo := NewSessionsRepository(client)

	t.Run("SaveAndGetSession", func(t *testing.T) {
		token := "test_token"
		session := &domain.RefreshSession{
			UserID:    uuid.New(),
			ExpiresAt: time.Now().Add(time.Hour),
		}
		err := repo.SaveSession(t.Context(), token, session)
		require.NoError(t, err)

		got, err := repo.GetSession(t.Context(), token)
		require.NoError(t, err)
		assert.Equal(t, session.UserID, got.UserID)
		assert.True(t, session.ExpiresAt.Equal(got.ExpiresAt))
	})

}
