package config

import (
	"github.com/spf13/viper"
)

type Config struct {
	DBURL                   string `mapstructure:"DB_URL"`
	GRPCPort                string `mapstructure:"GRPC_PORT"`
	RedisURL                string `mapstructure:"REDIS_URL"`
	PaymentServiceAddr      string `mapstructure:"PAYMENT_SERVICE_ADDR"`
	FleetServiceAddr        string `mapstructure:"FLEET_SERVICE_ADDR"`
	AuthServiceAddr         string `mapstructure:"AUTH_SERVICE_ADDR"`
	NotificationServiceAddr string `mapstructure:"NOTIFICATION_SERVICE_ADDR"`
}

func LoadConfig() (*Config, error) {
	viper.SetDefault("GRPC_PORT", "50053")
	viper.SetDefault("REDIS_URL", "localhost:6379")
	viper.SetDefault("PAYMENT_SERVICE_ADDR", "localhost:50054")
	viper.SetDefault("FLEET_SERVICE_ADDR", "localhost:50052")
	viper.SetDefault("AUTH_SERVICE_ADDR", "localhost:50051")
	viper.SetDefault("NOTIFICATION_SERVICE_ADDR", "localhost:50055")

	// Register env keys so viper.Unmarshal reads them even when no .env file is present.
	_ = viper.BindEnv("DB_URL")

	viper.SetConfigFile(".env")
	viper.SetConfigType("env")
	_ = viper.ReadInConfig()

	viper.AutomaticEnv()

	var config Config
	if err := viper.Unmarshal(&config); err != nil {
		return nil, err
	}

	return &config, nil
}
