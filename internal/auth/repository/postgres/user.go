package postgres

import (
	"context"
	"errors"
	"fmt"
	"mssgr/internal/auth/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}
func (r *UserRepository) CreateUser(ctx context.Context, user *domain.User) error {
	const op = "postgres.UserRepository.CreateUser"
	_, err := r.pool.Exec(ctx, "INSERT INTO users (id, email, password_hash, created_at, updated_at) VALUES ($1, $2, $3, $4, $5)", user.ID, user.Email, user.PasswordHash, user.CreatedAt, user.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrUserAlreadyExists
		}
		return fmt.Errorf("op: %s, %w", op, err)
	}
	return nil

}

func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	const op = "postgres.UserRepository.GetUserByEmail"
	var user domain.User
	err := r.pool.QueryRow(ctx, "SELECT id, email, password_hash, created_at, updated_at FROM users WHERE email = $1", email).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrInvalidCredentials
		}
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return &user, nil
}

func (r *UserRepository) GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	const op = "postgres.UserRepository.GetUserByID"
	var user domain.User
	err := r.pool.QueryRow(ctx, "SELECT id, email, password_hash, created_at, updated_at FROM users WHERE id = $1", id).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return &user, nil
}
