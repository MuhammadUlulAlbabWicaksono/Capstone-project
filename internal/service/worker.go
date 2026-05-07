package service

import (
	"context"
	"log/slog"
	"time"

	"bank-rendra-capstone/internal/cache"
	"bank-rendra-capstone/internal/metrics"
	"bank-rendra-capstone/internal/model"
	"bank-rendra-capstone/internal/repository"
)

type WorkerService struct {
	repo    *repository.PostgresRepository
	cache   *cache.RedisCache
	metric  *metrics.Metrics
	log     *slog.Logger
	timeout time.Duration
}

func NewWorkerService(repo *repository.PostgresRepository, cache *cache.RedisCache, metric *metrics.Metrics, log *slog.Logger, timeout time.Duration) *WorkerService {
	return &WorkerService{repo: repo, cache: cache, metric: metric, log: log, timeout: timeout}
}

func (s *WorkerService) HandleMessage(parent context.Context, msg model.QueueTransactionMessage) error {
	ctx, cancel := context.WithTimeout(parent, s.timeout)
	defer cancel()

	started := time.Now()
	tx, err := s.repo.ProcessTransaction(ctx, msg.TransactionID, msg.UserID, msg.Amount)
	metrics.ObserveDB(s.metric, "worker_process_transaction", started, err)
	if err != nil {
		s.log.Error("worker_failed", "transaction_id", msg.TransactionID, "trace_id", msg.TraceID, "error", err)
		return err
	}

	if s.cache != nil {
		_ = s.cache.SetTransaction(ctx, tx)
		if balance, balErr := s.repo.GetUserBalance(ctx, msg.UserID); balErr == nil {
			_ = s.cache.SetBalance(ctx, balance)
		}
	}

	s.log.Info("worker_processed", "transaction_id", msg.TransactionID, "status", tx.Status, "trace_id", msg.TraceID)
	return nil
}
