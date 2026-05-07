package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"bank-rendra-capstone/internal/cache"
	"bank-rendra-capstone/internal/config"
	"bank-rendra-capstone/internal/logger"
	"bank-rendra-capstone/internal/metrics"
	"bank-rendra-capstone/internal/queue"
	"bank-rendra-capstone/internal/repository"
	"bank-rendra-capstone/internal/service"
)

func main() {
	cfg := config.Load()
	log := logger.New(cfg.ServiceName).With("component", "worker")

	repo, err := repository.NewPostgresRepository(cfg.DBReadURL, cfg.DBWriteURL)
	if err != nil {
		log.Error("failed_init_repo", "error", err)
		os.Exit(1)
	}
	defer repo.Close()

	startCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := repo.Ping(startCtx); err != nil {
		log.Error("failed_ping_db", "error", err)
		os.Exit(1)
	}

	cacheClient := cache.NewRedisCache(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, cfg.CacheTTL)
	if err := cacheClient.Ping(startCtx); err != nil {
		log.Error("failed_ping_redis", "error", err)
		os.Exit(1)
	}
	defer cacheClient.Close()

	rabbitClient, err := queue.NewRabbitClient(cfg.RabbitURL, cfg.RabbitQueue)
	if err != nil {
		log.Error("failed_init_rabbit", "error", err)
		os.Exit(1)
	}
	defer rabbitClient.Close()

	registry := prometheus.NewRegistry()
	appMetrics := metrics.New(registry)

	workerService := service.NewWorkerService(repo, cacheClient, appMetrics, log, cfg.RequestTimeout)

	metricsServer := &http.Server{
		Addr:              ":9091",
		Handler:           metrics.Handler(registry),
		ReadHeaderTimeout: 3 * time.Second,
	}
	go func() {
		log.Info("worker_metrics_started", "port", 9091)
		if err := metricsServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("worker_metrics_failed", "error", err)
		}
	}()

	ctx, cancelConsume := context.WithCancel(context.Background())
	defer cancelConsume()

	go func() {
		log.Info("worker_consumer_started", "queue", cfg.RabbitQueue, "concurrency", cfg.WorkerConcurrency)
		err := rabbitClient.Consume(ctx, cfg.WorkerConcurrency, workerService.HandleMessage)
		if err != nil {
			log.Error("worker_consumer_failed", "error", err)
			os.Exit(1)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	<-sigCh

	cancelConsume()
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	_ = metricsServer.Shutdown(shutdownCtx)

	log.Info("worker_shutdown_complete")
	fmt.Println("worker shutdown")
}
