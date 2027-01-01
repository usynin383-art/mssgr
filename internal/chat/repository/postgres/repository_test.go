package postgres

import (
	"context"
	"fmt"
	"mssgr/internal/chat/domain"
	"mssgr/pkg/postgres"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestRepository(t *testing.T) {
	ctx := context.Background()

	pgContainer, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		tcpostgres.WithDatabase("testdb"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		tcpostgres.BasicWaitStrategies())

	require.NoError(t, err)

	t.Cleanup(func() {
		assert.NoError(t, pgContainer.Terminate(context.Background()))
	})

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	db, err := goose.OpenDBWithDriver("pgx", connStr)
	require.NoError(t, err)
	defer func() {
		assert.NoError(t, db.Close())
	}()

	require.NoError(t, goose.SetDialect("postgres"))
	require.NoError(t, goose.Up(db, "../../../../migrations"))

	pool, err := postgres.New(ctx, connStr)
	require.NoError(t, err)

	chatRepo := NewChatRepository(pool)
	msgRepo := NewMessageRepository(pool)

	t.Run("CreateDirectChat", func(t *testing.T) {
		u1 := uuid.New()
		u2 := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)
		directChat := domain.Chat{
			ID:        uuid.New(),
			Type:      domain.ChatTypeDirect,
			CreatedAt: now,
			UpdatedAt: now,
		}
		err := chatRepo.CreateDirectChat(t.Context(), directChat, u1, u2)
		require.NoError(t, err)
		err = chatRepo.CreateDirectChat(t.Context(), directChat, u2, u1)
		require.ErrorIs(t, err, domain.ErrDirectChatAlreadyExists)
	})
	t.Run("CreateGroupChat and IsMember", func(t *testing.T) {
		u1 := uuid.New()
		u2 := uuid.New()
		u3 := uuid.New()
		now := time.Now()
		groupChat := domain.Chat{
			ID:        uuid.New(),
			Type:      domain.ChatTypeGroup,
			CreatedAt: now,
			UpdatedAt: now,
		}
		err := chatRepo.CreateGroupChat(t.Context(), groupChat, u1, []uuid.UUID{u2})
		require.NoError(t, err)

		var isMember bool
		isMember, err = chatRepo.IsMember(t.Context(), groupChat.ID, u1)
		require.NoError(t, err)
		assert.True(t, isMember)
		isMember, err = chatRepo.IsMember(t.Context(), groupChat.ID, u2)
		require.NoError(t, err)
		assert.True(t, isMember)
		isMember, err = chatRepo.IsMember(t.Context(), groupChat.ID, u3)
		require.NoError(t, err)
		assert.False(t, isMember)

		memberIDs, err := chatRepo.GetChatMemberIDs(t.Context(), groupChat.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []uuid.UUID{u1, u2}, memberIDs)

		emptyMembers, err := chatRepo.GetChatMemberIDs(ctx, uuid.New())
		require.NoError(t, err)
		assert.Empty(t, emptyMembers)

	})
	t.Run("GetUserChats and UpdateLastRead", func(t *testing.T) {
		u1 := uuid.New()
		u2 := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)
		groupChat := domain.Chat{
			ID:        uuid.New(),
			Type:      domain.ChatTypeGroup,
			Title:     "test",
			CreatedAt: now,
			UpdatedAt: now,
		}
		err := chatRepo.CreateGroupChat(t.Context(), groupChat, u1, nil)
		require.NoError(t, err)
		chats, err := chatRepo.GetUserChats(t.Context(), u1)
		require.NoError(t, err)
		require.Len(t, chats, 1)
		chats[0].CreatedAt = chats[0].CreatedAt.UTC()
		chats[0].UpdatedAt = chats[0].UpdatedAt.UTC()
		assert.Equal(t, []domain.Chat{groupChat}, chats)

		err = chatRepo.UpdateLastRead(t.Context(), groupChat.ID, u1, uuid.New())
		require.NoError(t, err)

		err = chatRepo.UpdateLastRead(t.Context(), groupChat.ID, u2, uuid.New())
		assert.ErrorIs(t, err, domain.ErrNotChatMember)
	})
	t.Run("SaveMessage and idempotency", func(t *testing.T) {
		u1 := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)
		groupChat := domain.Chat{
			ID:        uuid.New(),
			Type:      domain.ChatTypeGroup,
			CreatedAt: now,
			UpdatedAt: now,
		}
		err := chatRepo.CreateGroupChat(t.Context(), groupChat, u1, nil)
		require.NoError(t, err)
		msg := domain.Message{
			ID:              uuid.New(),
			ChatID:          groupChat.ID,
			SenderID:        u1,
			ClientMessageID: uuid.New(),
			Content:         "test_message",
			CreatedAt:       now,
		}
		err = msgRepo.SaveMessage(t.Context(), msg)
		require.NoError(t, err)
		msg.ID = uuid.New()
		err = msgRepo.SaveMessage(t.Context(), msg)
		require.ErrorIs(t, err, domain.ErrDuplicateMessage)
	})
	t.Run("GetMessages cursor pagination", func(t *testing.T) {
		u1 := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)
		groupChat := domain.Chat{
			ID:        uuid.New(),
			Type:      domain.ChatTypeGroup,
			CreatedAt: now,
			UpdatedAt: now,
		}
		err := chatRepo.CreateGroupChat(t.Context(), groupChat, u1, nil)
		require.NoError(t, err)
		for i := range 5 {
			msg := domain.Message{
				ID:              uuid.New(),
				ChatID:          groupChat.ID,
				SenderID:        u1,
				ClientMessageID: uuid.New(),
				Content:         fmt.Sprintf("msg%d", i),
				CreatedAt:       now.Add(time.Duration(i) * time.Second),
			}
			err = msgRepo.SaveMessage(t.Context(), msg)
			require.NoError(t, err)
		}
		msgs, hasMore, err := msgRepo.GetMessages(t.Context(), groupChat.ID, nil, 3)
		require.NoError(t, err)
		assert.True(t, hasMore)
		assert.Len(t, msgs, 3)
		assert.True(t, msgs[0].Content == "msg4" && msgs[1].Content == "msg3" && msgs[2].Content == "msg2")

		olderMsgs, hasMore, err := msgRepo.GetMessages(t.Context(), groupChat.ID, &msgs[2].ID, 3)
		require.NoError(t, err)
		assert.False(t, hasMore)
		assert.Len(t, olderMsgs, 2)
		assert.True(t, olderMsgs[0].Content == "msg1" && olderMsgs[1].Content == "msg0")

		badID := uuid.New()
		_, _, err = msgRepo.GetMessages(t.Context(), groupChat.ID, &badID, 3)
		require.ErrorIs(t, err, domain.ErrInvalidCursor)
	})
}
