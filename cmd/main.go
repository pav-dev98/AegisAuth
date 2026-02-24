package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/yourusername/auth-service/internal/config"
	"github.com/yourusername/auth-service/internal/repository"
	"github.com/yourusername/auth-service/internal/server"
	"github.com/yourusername/auth-service/internal/service"
)

func main() {
	logger := zerolog.New(os.Stderr).With().Timestamp().Caller().Logger()
	logger.Info().Msg("Starting Auth Microservice...")

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed to load configuration")
	}

	userRepo, err := repository.NewUserRepository(cfg)
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed to initialize user repository")
	}
	defer userRepo.Close()

	tokenRepo, err := repository.NewTokenRepository(cfg)
	if err != nil {
		logger.Warn().Err(err).Msg("Failed to initialize token repository (Redis), continuing without blacklist")
		tokenRepo = &repository.NoOpTokenRepository{}
	}
	defer tokenRepo.Close()

	authService := service.NewAuthService(userRepo, tokenRepo, cfg)

	grpcServer, err := server.NewGRPCServer(cfg, authService)
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed to create gRPC server")
	}

	gatewayServer, err := server.NewGatewayServer(cfg, fmt.Sprintf("localhost:%s", cfg.ServerGRPCPort))
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed to create HTTP gateway")
	}

	errChan := make(chan error, 2)

	go func() {
		if err := grpcServer.Start(); err != nil {
			errChan <- fmt.Errorf("gRPC server error: %w", err)
		}
	}()

	go func() {
		if err := gatewayServer.Start(); err != nil {
			errChan <- fmt.Errorf("HTTP gateway error: %w", err)
		}
	}()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errChan:
		logger.Error().Err(err).Msg("Server error")
	case sig := <-sigChan:
		logger.Info().Msgf("Received signal: %v, shutting down gracefully", sig)
	}

	_, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	grpcServer.Stop()
	gatewayServer.Stop()

	logger.Info().Msg("Server stopped")
}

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
