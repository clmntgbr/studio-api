package config

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL           string
	ClerkWebhookSecret    string
	Port                  string
	Environment           string
	ClerkSecretKey        string
	ClerkFrontendAPI      string
	CORSAllowedOrigins    []string
	CORSAllowCredentials  bool
	CORSAllowMethods      []string
	CORSAllowHeaders      []string
	CORSMaxAge            int
	RateLimitMax          int
	RabbitMQURL           string
	RabbitMQExchange      string
	RabbitMQQueue         string
	RabbitMQRoutingKey    string
	RabbitMQRetryTTLMS    int
	WorkerMaxRetries      int
	OutboxPollInterval    time.Duration
	WorkerConcurrency     int
	CentrifugoURL         string
	CentrifugoAPIKey      string
	CentrifugoTokenSecret string
	CentrifugoPublicWSURL string
	S3Endpoint            string
	S3PublicEndpoint      string
	S3AccessKey           string
	S3SecretKey           string
	S3Region              string
	S3BucketMedia         string
	S3BucketRenders       string
	MinioWebhookSecret    string
	TrustProxy            bool
	TrustProxyCIDRs       []string
}

// IsProduction reports whether env is a production deployment (GO_ENV).
func IsProduction(env string) bool {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "production", "prod":
		return true
	default:
		return false
	}
}

func Load() *Config {
	// Fill only missing/empty keys from .env. Docker env_file can inject an
	// empty string for a key; godotenv.Load() would not override it, so a
	// later edit to the mounted .env would be ignored until recreate.
	if err := loadDotEnvFillEmpty(); err != nil {
		log.Println("no .env file found, using environment variables")
	}

	return &Config{
		DatabaseURL:           getEnv("DATABASE_URL"),
		ClerkWebhookSecret:    getEnvOrDefault("CLERK_WEBHOOK_SECRET", ""),
		Port:                  getEnvOrDefault("PORT", "3000"),
		Environment:           getEnv("GO_ENV"),
		ClerkSecretKey:        getEnvOrDefault("CLERK_SECRET_KEY", ""),
		ClerkFrontendAPI:      getEnvOrDefault("CLERK_FRONTEND_API", ""),
		CORSAllowedOrigins:    splitNonEmpty(getEnvOrDefault("CORS_ALLOWED_ORIGINS", "")),
		CORSAllowCredentials:  getEnvBool("CORS_ALLOW_CREDENTIALS"),
		CORSAllowMethods:      splitNonEmpty(getEnvOrDefault("CORS_ALLOW_METHODS", "")),
		CORSAllowHeaders:      splitNonEmpty(getEnvOrDefault("CORS_ALLOW_HEADERS", "")),
		CORSMaxAge:            getEnvIntOrDefault("CORS_MAX_AGE", 86400),
		RateLimitMax:          getEnvIntOrDefault("RATE_LIMIT_MAX", 0),
		TrustProxy:            getEnvBool("TRUST_PROXY"),
		TrustProxyCIDRs:       splitNonEmpty(getEnvOrDefault("TRUST_PROXY_CIDRS", "")),
		RabbitMQURL:           getEnv("RABBITMQ_URL"),
		RabbitMQExchange:      getEnvOrDefault("RABBITMQ_EXCHANGE", "domain.events"),
		RabbitMQQueue:         getEnvOrDefault("RABBITMQ_QUEUE", "domain.events"),
		RabbitMQRoutingKey:    getEnvOrDefault("RABBITMQ_ROUTING_KEY", "user.#,media.#"),
		RabbitMQRetryTTLMS:    getEnvIntOrDefault("RABBITMQ_RETRY_TTL_MS", 30000),
		WorkerMaxRetries:      getEnvIntOrDefault("WORKER_MAX_RETRIES", 3),
		OutboxPollInterval:    getEnvDuration("OUTBOX_POLL_INTERVAL", 2*time.Second),
		WorkerConcurrency:     getEnvIntOrDefault("WORKER_CONCURRENCY", 4),
		CentrifugoURL:         getEnv("CENTRIFUGO_URL"),
		CentrifugoAPIKey:      getEnv("CENTRIFUGO_API_KEY"),
		CentrifugoTokenSecret: getEnvOrDefault("CENTRIFUGO_TOKEN_SECRET", ""),
		CentrifugoPublicWSURL: getEnvOrDefault("CENTRIFUGO_PUBLIC_WS_URL", ""),
		S3Endpoint:            getEnvOrDefault("S3_ENDPOINT", "http://minio:9000"),
		S3PublicEndpoint:      getEnvOrDefault("S3_PUBLIC_ENDPOINT", "http://localhost:9000"),
		S3AccessKey:           getEnvOrDefault("S3_ACCESS_KEY", "devuser"),
		S3SecretKey:           getEnvOrDefault("S3_SECRET_KEY", "devpassword"),
		S3Region:              getEnvOrDefault("S3_REGION", "us-east-1"),
		S3BucketMedia:         getEnvOrDefault("S3_BUCKET_MEDIA", "media"),
		S3BucketRenders:       getEnvOrDefault("S3_BUCKET_RENDERS", "renders"),
		MinioWebhookSecret:    getEnvOrDefault("MINIO_WEBHOOK_SECRET", "dev-minio-webhook-secret"),
	}
}

func loadDotEnvFillEmpty() error {
	envMap, err := godotenv.Read()
	if err != nil {
		return err
	}
	for key, value := range envMap {
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, value)
		}
	}
	return nil
}

func getEnv(key string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	log.Panicf("required environment variable %s is not set", key)
	return ""
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvBool(key string) bool {
	value := os.Getenv(key)
	if value == "" {
		return false
	}

	return value == "true"
}

func getEnvInt(key string) int {
	value := os.Getenv(key)
	if value == "" {
		log.Panicf("required environment variable %s is not set", key)
		return 0
	}

	parsedValue, err := strconv.Atoi(value)
	if err != nil {
		log.Panicf("invalid integer for %s: %q", key, value)
		return 0
	}

	return parsedValue
}

func getEnvIntOrDefault(key string, defaultValue int) int {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	parsedValue, err := strconv.Atoi(value)
	if err != nil {
		log.Panicf("invalid integer for %s: %q", key, value)
		return 0
	}
	return parsedValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		log.Panicf("invalid duration for %s: %q", key, value)
		return 0
	}
	return parsed
}
