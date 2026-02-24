package config

import (
	"fmt"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	ServerGRPCPort   string `mapstructure:"SERVER_GRPC_PORT"`
	ServerHTTPPort   string `mapstructure:"SERVER_HTTP_PORT"`
	JWT_SECRET       string `mapstructure:"JWT_SECRET"`
	JWT_EXPIRY       int    `mapstructure:"JWT_EXPIRY"`
	REFRESH_EXPIRY   int    `mapstructure:"REFRESH_EXPIRY"`
	DB_DRIVER        string `mapstructure:"DB_DRIVER"`
	DB_URL           string `mapstructure:"DB_URL"`
	REDIS_URL        string `mapstructure:"REDIS_URL"`
	RATE_LIMIT_QPS   int    `mapstructure:"RATE_LIMIT_QPS"`
	RATE_LIMIT_BURST int    `mapstructure:"RATE_LIMIT_BURST"`
}

func Load() (*Config, error) {
	viper.SetConfigName(".env")
	viper.SetConfigType("env")
	viper.AddConfigPath(".")
	viper.AddConfigPath("./config")
	viper.AutomaticEnv()

	viper.SetDefault("SERVER_GRPC_PORT", "50051")
	viper.SetDefault("SERVER_HTTP_PORT", "8080")
	viper.SetDefault("JWT_SECRET", "your-super-secret-jwt-key-change-in-production")
	viper.SetDefault("JWT_EXPIRY", 15)
	viper.SetDefault("REFRESH_EXPIRY", 7)
	viper.SetDefault("DB_DRIVER", "sqlite")
	viper.SetDefault("DB_URL", "./auth.db")
	viper.SetDefault("REDIS_URL", "redis://localhost:6379")
	viper.SetDefault("RATE_LIMIT_QPS", 10)
	viper.SetDefault("RATE_LIMIT_BURST", 20)

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("failed to read config: %w", err)
		}
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &cfg, nil
}

func (c *Config) GetJWTExpiryDuration() time.Duration {
	return time.Duration(c.JWT_EXPIRY) * time.Minute
}

func (c *Config) GetRefreshExpiryDuration() time.Duration {
	return time.Duration(c.REFRESH_EXPIRY) * 24 * time.Hour
}
