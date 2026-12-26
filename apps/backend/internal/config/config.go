package config

import (
	"os"
	"strings"

	"github.com/go-playground/validator/v10"
	_ "github.com/joho/godotenv/autoload"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/v2"
	"github.com/rs/zerolog"
)

type Config struct {
	Primary       Primary              `koanf:"primary" validate:"required"`
	Server        ServerConfig         `koanf:"server" validate:"required"`
	Database      DatabaseConfig       `koanf:"database" validate:"required"`
	Auth          AuthConfig           `koanf:"auth" validate:"required"`
	Integration   IntegrationConfig    `koanf:"integration" validate:"required"`
	Observability *ObservabilityConfig `koanf:"observability"`
}

type Primary struct {
	Env string `koanf:"env" validate:"required"`
}

type ServerConfig struct {
	ReservationTimeoutSeconds int      `koanf:"reservation_timeout_seconds" validate:"omitempty,min=1,max=15"`
	ShutdownSeconds           int      `koanf:"shutdown_seconds" validate:"gt=0"`
	Port                      string   `koanf:"port" validate:"required"`
	ReadTimeout               int      `koanf:"read_timeout" validate:"required"`
	WriteTimeout              int      `koanf:"write_timeout" validate:"required"`
	IdleTimeout               int      `koanf:"idle_timeout" validate:"required"`
	CORSAllowedOrigins        []string `koanf:"cors_allowed_origins" validate:"required"`
}

type DatabaseConfig struct {
	Host            string `koanf:"host" validate:"required"`
	Port            int    `koanf:"port" validate:"required"`
	User            string `koanf:"user" validate:"required"`
	Password        string `koanf:"password"`
	Name            string `koanf:"name" validate:"required"`
	SSLMode         string `koanf:"ssl_mode" validate:"required"`
	MaxOpenConns    int    `koanf:"max_open_conns" validate:"min=1,max=10000"`
	ConnMaxLifetime int    `koanf:"conn_max_lifetime" validate:"required"`
	ConnMaxIdleTime int    `koanf:"conn_max_idle_time" validate:"required"`
}

type IntegrationConfig struct {
	AdmissionBeforeMinutes    int    `koanf:"admission_before_minutes" validate:"min=0,max=1440"`
	AdmissionAfterMinutes     int    `koanf:"admission_after_minutes" validate:"min=0,max=1440"`
	CancellationBeforeMinutes int    `koanf:"cancellation_before_minutes" validate:"min=0,max=10080"`
	RazorpayKey               string `koanf:"razorpay_key"`
	RazorpaySecret            string `koanf:"razorpay_secret"`
	RazorpayRefundIdempotency bool   `koanf:"razorpay_refund_idempotency"`
	RazorpayWebhookSecret     string `koanf:"razorpay_webhook_secret"`
	TMDBToken                 string `koanf:"tmdb_token"`
	ResendAPIKey              string `koanf:"resend_api_key"`
}

type AuthConfig struct {
	WebhookSecret string `koanf:"webhook_secret"`
	SecretKey     string `koanf:"secret_key"`
}

func LoadConfig() (*Config, error) {
	logger := zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr}).With().Timestamp().Logger()

	k := koanf.New(".")

	err := k.Load(env.Provider("MRS_", ".", func(s string) string {
		return strings.ToLower(strings.TrimPrefix(s, "MRS_"))
	}), nil)
	if err != nil {
		logger.Fatal().Err(err).Msg("could not load initial env variables")
	}

	mainConfig := &Config{Server: ServerConfig{ShutdownSeconds: 30}}

	err = k.Unmarshal("", mainConfig)
	if err != nil {
		logger.Fatal().Err(err).Msg("could not unmarshal main config")
	}

	validate := validator.New()

	err = validate.Struct(mainConfig)
	if err != nil {
		logger.Fatal().Err(err).Msg("config validation failed")
	}

	// Set default observability config if not provided
	if mainConfig.Observability == nil {
		mainConfig.Observability = DefaultObservabilityConfig()
	}

	// Override service name and environment from primary config
	mainConfig.Observability.ServiceName = "movie-reservation-system"
	mainConfig.Observability.Environment = mainConfig.Primary.Env

	// Validate observability config
	if err := mainConfig.Observability.Validate(); err != nil {
		logger.Fatal().Err(err).Msg("invalid observability config")
	}

	return mainConfig, nil
}
