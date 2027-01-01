package postgres

import (
	"context"
	"errors"
	"fmt"
	"mssgr/internal/chat/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ChatRepository struct {
	pool *pgxpool.Pool
}

func NewChatRepository(pool *pgxpool.Pool) *ChatRepository {
	return &ChatRepository{pool: pool}
}

func (r *ChatRepository) CreateDirectChat(ctx context.Context, chat domain.Chat, user1ID uuid.UUID, user2ID uuid.UUID) error {
	const op = "postgres.ChatRepository.CreateDirectChat"
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existingID uuid.UUID
	err = tx.QueryRow(ctx, `
	SELECT c.id FROM chats c
	JOIN chat_members cm1 ON cm1.chat_id = c.id AND cm1.user_id = $1
	JOIN chat_members cm2 ON cm2.chat_id = c.id AND cm2.user_id = $2
	WHERE c.type = $3
	LIMIT 1`,
		user1ID, user2ID, domain.ChatTypeDirect,
	).Scan(&existingID)
	if err == nil {
		return domain.ErrDirectChatAlreadyExists
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	_, err = tx.Exec(ctx, `
    INSERT INTO chats (id, type, title, created_at, updated_at)
    VALUES ($1, $2, $3, $4, $5)`,
		chat.ID, chat.Type, chat.Title, chat.CreatedAt, chat.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}

	_, err = tx.Exec(ctx, `
    INSERT INTO chat_members (chat_id, user_id, role, joined_at)
    VALUES ($1, $2, $3, $4), ($1, $5, $3, $4)`,
		chat.ID, user1ID, domain.MemberRoleMember, chat.CreatedAt, user2ID,
	)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	return nil
}

func (r *ChatRepository) CreateGroupChat(ctx context.Context, chat domain.Chat, creatorID uuid.UUID, memberIDs []uuid.UUID) error {
	const op = "postgres.ChatRepository.CreateGroupChat"
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
    INSERT INTO chats (id, type, title, created_at, updated_at)
    VALUES ($1, $2, $3, $4, $5)`,
		chat.ID, chat.Type, chat.Title, chat.CreatedAt, chat.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}

	_, err = tx.Exec(ctx, `
    INSERT INTO chat_members (chat_id, user_id, role, joined_at)
    VALUES ($1, $2, $3, $4)`,
		chat.ID, creatorID, domain.MemberRoleAdmin, chat.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}

	for _, memberID := range memberIDs {
		if memberID == creatorID {
			continue
		}
		_, err = tx.Exec(ctx, `
    		INSERT INTO chat_members (chat_id, user_id, role, joined_at)
    		VALUES ($1, $2, $3, $4)
			ON CONFLICT (chat_id, user_id) DO NOTHING`,
			chat.ID, memberID, domain.MemberRoleMember, chat.CreatedAt,
		)
		if err != nil {
			return fmt.Errorf("op: %s, %w", op, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	return nil
}
func (r *ChatRepository) IsMember(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (bool, error) {
	const op = "postgres.ChatRepository.IsMember"

	var exists bool
	query := `
	SELECT EXISTS(
	SELECT 1
    FROM chat_members
    WHERE chat_id = $1 AND user_id = $2)`

	err := r.pool.QueryRow(ctx, query, chatID, userID).Scan(&exists)

	if err != nil {
		return false, fmt.Errorf("op: %s, %w", op, err)
	}

	return exists, nil
}
func (r *ChatRepository) UpdateLastRead(ctx context.Context, chatID uuid.UUID, userID, lastReadMessageID uuid.UUID) error {
	const op = "postgres.ChatRepository.UpdateLastRead"

	query := `
	UPDATE chat_members
	SET last_read_message_id = $1
	WHERE chat_id = $2 AND user_id = $3
	`
	ct, err := r.pool.Exec(ctx, query, lastReadMessageID, chatID, userID)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("op: %s, %w", op, domain.ErrNotChatMember)
	}

	return nil
}
func (r *ChatRepository) GetUserChats(ctx context.Context, userID uuid.UUID) ([]domain.Chat, error) {
	const op = "postgres.ChatRepository.GetUserChats"

	query := `
	SELECT c.id, c.type, c.title, c.created_at, c.updated_at
	FROM chats c JOIN chat_members cm ON c.id = cm.chat_id
	WHERE cm.user_id = $1
	ORDER BY c.updated_at DESC`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	defer rows.Close()

	chats := make([]domain.Chat, 0)

	for rows.Next() {
		var chat domain.Chat
		err = rows.Scan(&chat.ID, &chat.Type, &chat.Title, &chat.CreatedAt, &chat.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("op: %s, %w", op, err)
		}
		chats = append(chats, chat)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}

	return chats, nil
}
func (r *ChatRepository) GetChatMemberIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	const op = "postgres.ChatRepository.GetChatMemberIDs"

	rows, err := r.pool.Query(ctx, "SELECT user_id FROM chat_members WHERE chat_id = $1", chatID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	defer rows.Close()

	var memberIDs []uuid.UUID

	for rows.Next() {
		var id uuid.UUID
		err = rows.Scan(&id)
		if err != nil {
			return nil, fmt.Errorf("op: %s, %w", op, err)
		}
		memberIDs = append(memberIDs, id)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return memberIDs, nil
}
