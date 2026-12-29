package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	DBURL              string `mapstructure:"DB_URL"`
	GRPCPort           string `mapstructure:"GRPC_PORT"`
	RedisURL           string `mapstructure:"REDIS_URL"`
	BookingServiceAddr string `mapstructure:"BOOKING_SERVICE_ADDR"`

	// SMTP settings (defaults point at local Mailpit)
	SMTPHost string `mapstructure:"SMTP_HOST"`
	SMTPPort int    `mapstructure:"SMTP_PORT"`
	SMTPFrom string `mapstructure:"SMTP_FROM"`
	SMTPUser string `mapstructure:"SMTP_USER"`
	SMTPPass string `mapstructure:"SMTP_PASS"`

	// Comma-separated Go durations, e.g. "24h,1h"
	ReminderOffsetsRaw string          `mapstructure:"REMINDER_OFFSETS"`
	ReminderOffsets    []time.Duration `mapstructure:"-"`
}

func LoadConfig() (*Config, error) {
	viper.SetDefault("GRPC_PORT", "50055")
	viper.SetDefault("REDIS_URL", "localhost:6379")
	viper.SetDefault("BOOKING_SERVICE_ADDR", "localhost:50053")
	viper.SetDefault("SMTP_HOST", "localhost")
	viper.SetDefault("SMTP_PORT", 1025)
	viper.SetDefault("SMTP_FROM", "no-reply@busticket.local")
	viper.SetDefault("REMINDER_OFFSETS", "24h,1h")

	// Register env keys so viper.Unmarshal reads them even when no .env file is present.
	_ = viper.BindEnv("DB_URL")
	_ = viper.BindEnv("SMTP_USER")
	_ = viper.BindEnv("SMTP_PASS")

	viper.SetConfigFile(".env")
	viper.SetConfigType("env")
	_ = viper.ReadInConfig()

	viper.AutomaticEnv()

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, err
	}

	offsets, err := ParseReminderOffsets(cfg.ReminderOffsetsRaw)
	if err != nil {
		return nil, err
	}
	cfg.ReminderOffsets = offsets

	return &cfg, nil
}

// ParseReminderOffsets parses a comma-separated list of positive Go durations (e.g. "24h,1h").
func ParseReminderOffsets(raw string) ([]time.Duration, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	parts := strings.Split(raw, ",")
	offsets := make([]time.Duration, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		d, err := time.ParseDuration(trimmed)
		if err != nil {
			return nil, fmt.Errorf("invalid reminder offset %q: %w", trimmed, err)
		}
		if d <= 0 {
			return nil, fmt.Errorf("reminder offset %q must be positive", trimmed)
		}
		offsets = append(offsets, d)
	}
	return offsets, nil
}
