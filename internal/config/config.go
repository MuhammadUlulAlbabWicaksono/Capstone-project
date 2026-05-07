package config

import (
	"log"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Mode        string
	ServiceName string
	HTTPPort    string

	DBWriteURL string
	DBReadURL  string

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	RabbitURL   string
	RabbitQueue string

	RequestTimeout time.Duration
	RetryAttempts  int
	RetryBackoff   time.Duration

	RateLimitRequests int
	RateLimitWindow   time.Duration

	QueueMaxDepth int
	CacheTTL      time.Duration

	CircuitFailureThreshold int
	CircuitOpenTimeout      time.Duration
	CircuitHalfOpenSuccess  int

	BaselineReadDelay  time.Duration
	BaselineWriteDelay time.Duration

	WorkerConcurrency int
}

func Load() Config {
	cfg := Config{
		Mode:        envString("MODE", "baseline"),
		ServiceName: envString("SERVICE_NAME", "bank-service"),
		HTTPPort:    envString("HTTP_PORT", "8080"),

		DBWriteURL: envString("DB_WRITE_URL", "postgres://bank:bank@postgres:5432/bankdb?sslmode=disable"),
		DBReadURL:  envString("DB_READ_URL", "postgres://bank:bank@postgres:5432/bankdb?sslmode=disable"),

		RedisAddr:     envString("REDIS_ADDR", "redis:6379"),
		RedisPassword: envString("REDIS_PASSWORD", ""),
		RedisDB:       envInt("REDIS_DB", 0),

		RabbitURL:   envString("RABBIT_URL", "amqp://guest:guest@rabbitmq:5672/"),
		RabbitQueue: envString("RABBIT_QUEUE", "tx.create"),

		RequestTimeout: envDuration("REQUEST_TIMEOUT", 800*time.Millisecond),
		RetryAttempts:  envInt("RETRY_ATTEMPTS", 1),
		RetryBackoff:   envDuration("RETRY_BACKOFF", 120*time.Millisecond),

		RateLimitRequests: envInt("RATE_LIMIT_REQUESTS", 150),
		RateLimitWindow:   envDuration("RATE_LIMIT_WINDOW", time.Second),

		QueueMaxDepth: envInt("QUEUE_MAX_DEPTH", 5000),
		CacheTTL:      envDuration("CACHE_TTL", 3*time.Second),

		CircuitFailureThreshold: envInt("CIRCUIT_FAILURE_THRESHOLD", 10),
		CircuitOpenTimeout:      envDuration("CIRCUIT_OPEN_TIMEOUT", 5*time.Second),
		CircuitHalfOpenSuccess:  envInt("CIRCUIT_HALF_OPEN_SUCCESS", 3),

		BaselineReadDelay:  envDuration("BASELINE_READ_DELAY", 70*time.Millisecond),
		BaselineWriteDelay: envDuration("BASELINE_WRITE_DELAY", 120*time.Millisecond),

		WorkerConcurrency: envInt("WORKER_CONCURRENCY", 8),
	}

	if cfg.DBReadURL == "" {
		cfg.DBReadURL = cfg.DBWriteURL
	}

	return cfg
}

func envString(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		log.Printf("invalid int for %s, using default %d", key, fallback)
		return fallback
	}
	return i
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		log.Printf("invalid duration for %s, using default %s", key, fallback)
		return fallback
	}
	return d
}
