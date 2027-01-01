package postgres

import (
	"context"
	"errors"
	"fmt"
	"mssgr/internal/chat/domain"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MessageRepository struct {
	pool *pgxpool.Pool
}

func NewMessageRepository(pool *pgxpool.Pool) *MessageRepository {
	return &MessageRepository{pool: pool}
}
func (r *MessageRepository) SaveMessage(ctx context.Context, msg domain.Message) error {
	const op = "postgres.MessageRepository.SaveMessage"
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	query1 := `
				INSERT INTO messages (id, chat_id, sender_id, client_message_id, content, created_at)
				VALUES ($1, $2, $3, $4, $5, $6)`

	query2 := `
				UPDATE chats SET updated_at = $1
				WHERE id = $2
				`
	_, err = tx.Exec(ctx, query1, msg.ID, msg.ChatID, msg.SenderID, msg.ClientMessageID, msg.Content, msg.CreatedAt)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("op: %s, %w", op, domain.ErrDuplicateMessage)
		}
		return fmt.Errorf("op: %s, %w", op, err)
	}

	_, err = tx.Exec(ctx, query2, msg.CreatedAt, msg.ChatID)

	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	return nil
}
func (r *MessageRepository) GetMessages(ctx context.Context, chatID uuid.UUID, beforeMessageID *uuid.UUID, limit int) ([]domain.Message, bool, error) {
	const op = "postgres.MessageRepository.GetMessages"
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	var rows pgx.Rows
	var err error

	if beforeMessageID == nil {
		query := `
	SELECT id, chat_id, sender_id, client_message_id, content, created_at
	FROM messages
	WHERE chat_id = $1
	ORDER BY created_at DESC, id DESC
	LIMIT $2`
		rows, err = r.pool.Query(ctx, query, chatID, limit+1)
	} else {
		var cursorCreatedAt time.Time
		err = r.pool.QueryRow(ctx, `
		SELECT created_at 
		FROM messages 
		WHERE id = $1 AND chat_id = $2`, *beforeMessageID, chatID).Scan(&cursorCreatedAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, false, fmt.Errorf("op: %s, %w", op, domain.ErrInvalidCursor)
			}
			return nil, false, fmt.Errorf("op: %s, %w", op, err)
		}
		query := `
	SELECT id, chat_id, sender_id, client_message_id, content, created_at
	FROM messages
	WHERE chat_id = $1 AND (created_at, id) < ($2, $3)
	ORDER BY created_at DESC, id DESC
	LIMIT $4
`
		rows, err = r.pool.Query(ctx, query, chatID, cursorCreatedAt, *beforeMessageID, limit+1)
	}
	if err != nil {
		return nil, false, fmt.Errorf("op: %s, %w", op, err)
	}

	defer rows.Close()
	msgs := make([]domain.Message, 0, limit+1)
	for rows.Next() {
		var msg domain.Message
		err = rows.Scan(&msg.ID, &msg.ChatID, &msg.SenderID, &msg.ClientMessageID, &msg.Content, &msg.CreatedAt)
		if err != nil {
			return nil, false, fmt.Errorf("op: %s, %w", op, err)
		}
		msgs = append(msgs, msg)
	}
	err = rows.Err()
	if err != nil {
		return nil, false, fmt.Errorf("op: %s, %w", op, err)
	}
	var hasMore bool
	if len(msgs) > limit {
		hasMore = true
		msgs = msgs[:limit]
	}
	return msgs, hasMore, nil
}
