package config

import (
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	DBURL                    string        `mapstructure:"DB_URL"`
	GRPCPort                 string        `mapstructure:"GRPC_PORT"`
	JWTSecret                string        `mapstructure:"JWT_SECRET"`
	TokenDuration            time.Duration `mapstructure:"TOKEN_DURATION"`
	EmailVerificationEnabled bool          `mapstructure:"EMAIL_VERIFICATION_ENABLED"`
	VerificationCodeTTL      time.Duration `mapstructure:"VERIFICATION_CODE_TTL"`
	NotificationServiceAddr  string        `mapstructure:"NOTIFICATION_SERVICE_ADDR"`
}

func LoadConfig() (*Config, error) {
	viper.SetDefault("GRPC_PORT", "50051")
	viper.SetDefault("TOKEN_DURATION", 24*time.Hour)
	viper.SetDefault("JWT_SECRET", "super-secret-key")
	viper.SetDefault("EMAIL_VERIFICATION_ENABLED", true)
	viper.SetDefault("VERIFICATION_CODE_TTL", 15*time.Minute)
	viper.SetDefault("NOTIFICATION_SERVICE_ADDR", "localhost:50055")

	// Register env keys so viper.Unmarshal reads them even when no .env file is present.
	_ = viper.BindEnv("DB_URL")

	// Load .env file if present (ignored in prod where real env vars are set)
	viper.SetConfigFile(".env")
	viper.SetConfigType("env")
	_ = viper.ReadInConfig() // non-fatal if .env is missing

	viper.AutomaticEnv()

	var config Config
	if err := viper.Unmarshal(&config); err != nil {
		return nil, err
	}

	return &config, nil
}
