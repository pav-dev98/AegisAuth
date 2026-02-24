package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/yourusername/auth-service/internal/config"
)

type TokenRepository interface {
	BlacklistToken(ctx context.Context, token string, ttl time.Duration) error
	IsBlacklisted(ctx context.Context, token string) (bool, error)
	Close() error
}

type tokenRepository struct {
	client *redis.Client
}

func NewTokenRepository(cfg *config.Config) (TokenRepository, error) {
	opt, err := redis.ParseURL(cfg.REDIS_URL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Redis URL: %w", err)
	}

	client := redis.NewClient(opt)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	return &tokenRepository{client: client}, nil
}

func (r *tokenRepository) BlacklistToken(ctx context.Context, token string, ttl time.Duration) error {
	key := "blacklist:" + token
	return r.client.Set(ctx, key, "1", ttl).Err()
}

func (r *tokenRepository) IsBlacklisted(ctx context.Context, token string) (bool, error) {
	key := "blacklist:" + token
	result, err := r.client.Exists(ctx, key).Result()
	if err != nil {
		return false, err
	}
	return result > 0, nil
}

func (r *tokenRepository) Close() error {
	return r.client.Close()
}
