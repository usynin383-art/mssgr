package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	authv1 "mssgr/gen/go/auth/v1"
	grpcDelivery "mssgr/internal/auth/delivery/grpc"
	postgresRepo "mssgr/internal/auth/repository/postgres"
	redisRepo "mssgr/internal/auth/repository/redis"
	"mssgr/internal/auth/service"
	"mssgr/internal/config"
	"mssgr/pkg/hasher"
	"mssgr/pkg/interceptor"
	"mssgr/pkg/jwt"
	"mssgr/pkg/logger"
	"mssgr/pkg/postgres"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to run app: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	log := logger.New(cfg.Env)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dsn := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		cfg.PostgresUser,
		cfg.PostgresPassword,
		cfg.PostgresHost,
		cfg.PostgresPort,
		cfg.PostgresDB,
	)

	pool, err := postgres.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()

	redisClient := redis.NewClient(&redis.Options{
		Addr:     net.JoinHostPort(cfg.RedisHost, cfg.RedisPort),
		Password: cfg.RedisPassword,
		DB:       0,
	})

	if err := redisClient.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping redis: %w", err)
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Error("failed to close redis client", slog.Any("error", err))
		}
	}()

	userRepo := postgresRepo.NewUserRepository(pool)
	sessionRepo := redisRepo.NewSessionsRepository(redisClient)
	hasher := hasher.NewBcryptHasher(10)
	tokenManager := jwt.NewManager(cfg.JWTSecret, cfg.AccessTTL)
	authService := service.NewAuthService(userRepo, sessionRepo, hasher, tokenManager, cfg.RefreshTTL)
	authHandler := grpcDelivery.NewHandler(authService)

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptor.NewRecoveryInterceptor(log),
			interceptor.NewLoggingInterceptor(log),
		),
	)
	authv1.RegisterAuthServer(grpcServer, authHandler)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.GRPCPort))
	if err != nil {
		return fmt.Errorf("listen tcp: %w", err)
	}

	stopCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("starting grpc server", slog.Int("port", cfg.GRPCPort))
		if err := grpcServer.Serve(lis); err != nil {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("grpc server failed: %w", err)
	case <-stopCtx.Done():
		log.Info("shutting down grpc server")
		grpcServer.GracefulStop()
	}

	return nil
}
