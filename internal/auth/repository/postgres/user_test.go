package postgres_test

import (
	"context"
	"mssgr/internal/auth/domain"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	userrepo "mssgr/internal/auth/repository/postgres"
	"mssgr/pkg/postgres"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserRepository(t *testing.T) {
	ctx := context.Background()

	pgContainer, err := tcpostgres.Run(ctx, "postgres:16-alpine", tcpostgres.WithDatabase("testdb"), tcpostgres.WithUsername("test"), tcpostgres.WithPassword("test"), tcpostgres.BasicWaitStrategies())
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

	t.Cleanup(func() {
		pool.Close()
	})

	repo := userrepo.NewUserRepository(pool)

	t.Run("create and get user success", func(t *testing.T) {
		user := &domain.User{ID: uuid.New(), Email: "test@example.com", PasswordHash: "hashed_secret"}
		err := repo.CreateUser(ctx, user)
		require.NoError(t, err)

		gotByEmail, err := repo.GetUserByEmail(ctx, "test@example.com")
		require.NoError(t, err)
		assert.Equal(t, user.ID, gotByEmail.ID)
		assert.Equal(t, user.Email, gotByEmail.Email)
		assert.Equal(t, user.PasswordHash, gotByEmail.PasswordHash)
		assert.NotZero(t, gotByEmail.CreatedAt)
		assert.NotZero(t, gotByEmail.UpdatedAt)

		gotByID, err := repo.GetUserByID(ctx, user.ID)
		require.NoError(t, err)
		assert.Equal(t, gotByEmail, gotByID)
	})

	t.Run("create duplicate email returns ErrUserAlreadyExists", func(t *testing.T) {
		err := repo.CreateUser(ctx, &domain.User{ID: uuid.New(), Email: "test@example.com", PasswordHash: "hashed_secret"})
		require.ErrorIs(t, err, domain.ErrUserAlreadyExists)
	})

	t.Run("get non-existent user returns domain errors", func(t *testing.T) {
		_, err := repo.GetUserByEmail(ctx, "missing@example.com")
		require.ErrorIs(t, err, domain.ErrInvalidCredentials)

		_, err = repo.GetUserByID(ctx, uuid.New())
		require.ErrorIs(t, err, domain.ErrUserNotFound)
	})
}
