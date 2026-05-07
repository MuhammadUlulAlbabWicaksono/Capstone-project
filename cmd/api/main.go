package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"bank-rendra-capstone/internal/cache"
	"bank-rendra-capstone/internal/config"
	"bank-rendra-capstone/internal/httpapi"
	"bank-rendra-capstone/internal/logger"
	"bank-rendra-capstone/internal/metrics"
	"bank-rendra-capstone/internal/middleware"
	"bank-rendra-capstone/internal/queue"
	"bank-rendra-capstone/internal/repository"
	"bank-rendra-capstone/internal/service"
)

func main() {
	cfg := config.Load()
	log := logger.New(cfg.ServiceName).With("mode", cfg.Mode)

	repo, err := repository.NewPostgresRepository(cfg.DBReadURL, cfg.DBWriteURL)
	if err != nil {
		log.Error("failed_init_repo", "error", err)
		os.Exit(1)
	}
	defer repo.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := repo.Ping(ctx); err != nil {
		log.Error("failed_ping_db", "error", err)
		os.Exit(1)
	}

	registry := prometheus.NewRegistry()
	appMetrics := metrics.New(registry)

	var txService service.TransactionService
	var redisCache *cache.RedisCache
	var rabbitClient *queue.RabbitClient
	var rateLimiter *middleware.RateLimiter

	if strings.EqualFold(cfg.Mode, "optimized") {
		redisCache = cache.NewRedisCache(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, cfg.CacheTTL)
		if err := redisCache.Ping(ctx); err != nil {
			log.Error("failed_ping_redis", "error", err)
			os.Exit(1)
		}
		defer redisCache.Close()

		rabbitClient, err = queue.NewRabbitClient(cfg.RabbitURL, cfg.RabbitQueue)
		if err != nil {
			log.Error("failed_init_rabbitmq", "error", err)
			os.Exit(1)
		}
		defer rabbitClient.Close()

		txService = service.NewOptimizedService(
			repo,
			redisCache,
			rabbitClient,
			appMetrics,
			cfg.CircuitFailureThreshold,
			cfg.CircuitHalfOpenSuccess,
			cfg.CircuitOpenTimeout,
			cfg.RequestTimeout,
			cfg.RetryAttempts,
			cfg.RetryBackoff,
			cfg.QueueMaxDepth,
		)

		rateLimiter = middleware.NewRateLimiter(cfg.RateLimitRequests, cfg.RateLimitWindow)
	} else {
		txService = service.NewBaselineService(repo, cfg.BaselineReadDelay, cfg.BaselineWriteDelay, appMetrics)
	}

	router := httpapi.NewRouter(httpapi.RouterInput{
		Service:     txService,
		Metrics:     appMetrics,
		Registry:    registry,
		Log:         log,
		Mode:        cfg.Mode,
		RateLimiter: rateLimiter,
	})

	server := &http.Server{
		Addr:              fmt.Sprintf(":%s", cfg.HTTPPort),
		Handler:           router,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("http_server_started", "port", cfg.HTTPPort)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("http_server_failed", "error", err)
			os.Exit(1)
		}
	}()

	waitForShutdown(log, server)
}

func waitForShutdown(log *slog.Logger, server *http.Server) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Error("http_server_shutdown_failed", "error", err)
		return
	}
	log.Info("http_server_shutdown_complete")
}
