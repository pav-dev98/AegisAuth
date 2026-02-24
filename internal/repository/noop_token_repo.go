package repository

import (
	"context"
	"time"
)

type NoOpTokenRepository struct{}

func (n *NoOpTokenRepository) BlacklistToken(ctx context.Context, token string, ttl time.Duration) error {
	return nil
}

func (n *NoOpTokenRepository) IsBlacklisted(ctx context.Context, token string) (bool, error) {
	return false, nil
}

func (n *NoOpTokenRepository) Close() error {
	return nil
}
