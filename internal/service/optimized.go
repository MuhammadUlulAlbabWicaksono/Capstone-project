package service

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"bank-rendra-capstone/internal/cache"
	"bank-rendra-capstone/internal/metrics"
	"bank-rendra-capstone/internal/model"
	"bank-rendra-capstone/internal/protection"
	"bank-rendra-capstone/internal/queue"
	"bank-rendra-capstone/internal/repository"
	"bank-rendra-capstone/internal/requestctx"
)

type OptimizedService struct {
	repo   *repository.PostgresRepository
	cache  *cache.RedisCache
	queue  *queue.RabbitClient
	metric *metrics.Metrics

	dbCircuit    *protection.CircuitBreaker
	queueCircuit *protection.CircuitBreaker

	requestTimeout time.Duration
	retryAttempts  int
	retryBackoff   time.Duration
	queueMaxDepth  int
}

func NewOptimizedService(
	repo *repository.PostgresRepository,
	cache *cache.RedisCache,
	queue *queue.RabbitClient,
	m *metrics.Metrics,
	failureThreshold int,
	halfOpenSuccess int,
	openTimeout time.Duration,
	requestTimeout time.Duration,
	retryAttempts int,
	retryBackoff time.Duration,
	queueMaxDepth int,
) *OptimizedService {
	return &OptimizedService{
		repo:           repo,
		cache:          cache,
		queue:          queue,
		metric:         m,
		dbCircuit:      protection.NewCircuitBreaker("db", failureThreshold, halfOpenSuccess, openTimeout),
		queueCircuit:   protection.NewCircuitBreaker("queue", failureThreshold, halfOpenSuccess, openTimeout),
		requestTimeout: requestTimeout,
		retryAttempts:  retryAttempts,
		retryBackoff:   retryBackoff,
		queueMaxDepth:  queueMaxDepth,
	}
}

func (s *OptimizedService) CreateTransaction(ctx context.Context, req model.CreateTransactionRequest) (model.CreateTransactionResponse, int, *AppError) {
	if err := ValidateCreateTransaction(req); err != nil {
		return model.CreateTransactionResponse{}, 0, err
	}

	depth, err := s.inspectQueueDepth()
	if err != nil {
		if errors.Is(err, protection.ErrCircuitOpen) {
			return model.CreateTransactionResponse{}, 0, NewAppError(http.StatusServiceUnavailable, "queue dependency unavailable (circuit open)", err)
		}
		return model.CreateTransactionResponse{}, 0, NewAppError(http.StatusServiceUnavailable, "failed to inspect queue depth", err)
	}
	if depth >= s.queueMaxDepth {
		return model.CreateTransactionResponse{}, 0, NewAppError(http.StatusServiceUnavailable, "system under high load, retry later", nil)
	}

	txID := uuid.NewString()
	now := time.Now()
	message := model.QueueTransactionMessage{
		TraceID:       requestctx.TraceID(ctx),
		TransactionID: txID,
		UserID:        req.UserID,
		Amount:        req.Amount,
		CreatedAt:     now,
	}

	err = protection.Retry(ctx, s.retryAttempts, s.retryBackoff, func(parent context.Context) error {
		timeoutCtx, cancel := context.WithTimeout(parent, s.requestTimeout)
		defer cancel()

		return s.queueCircuit.Execute(func() error {
			return s.queue.Publish(timeoutCtx, message)
		})
	})
	if err != nil {
		if errors.Is(err, protection.ErrCircuitOpen) {
			return model.CreateTransactionResponse{}, 0, NewAppError(http.StatusServiceUnavailable, "queue dependency unavailable (circuit open)", err)
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return model.CreateTransactionResponse{}, 0, NewAppError(http.StatusGatewayTimeout, "queue publish timeout", err)
		}
		return model.CreateTransactionResponse{}, 0, NewAppError(http.StatusServiceUnavailable, "failed to queue transaction", err)
	}

	pending := model.Transaction{
		ID:        txID,
		UserID:    req.UserID,
		Amount:    req.Amount,
		Status:    "pending",
		CreatedAt: now,
		UpdatedAt: now,
	}
	_ = s.cache.SetTransaction(ctx, pending)

	return model.CreateTransactionResponse{TransactionID: txID, Status: "pending"}, http.StatusAccepted, nil
}

func (s *OptimizedService) GetTransaction(ctx context.Context, transactionID string) (model.Transaction, *AppError) {
	if transactionID == "" {
		return model.Transaction{}, NewAppError(http.StatusBadRequest, "transaction id is required", nil)
	}

	if value, hit, err := s.cache.GetTransaction(ctx, transactionID); err == nil && hit {
		s.metric.CacheOperationsTotal.WithLabelValues("hit", "transaction").Inc()
		return value, nil
	} else {
		s.metric.CacheOperationsTotal.WithLabelValues("miss", "transaction").Inc()
		if err != nil {
			s.metric.CacheOperationsTotal.WithLabelValues("error", "transaction").Inc()
		}
	}

	var result model.Transaction
	err := protection.Retry(ctx, s.retryAttempts, s.retryBackoff, func(parent context.Context) error {
		timeoutCtx, cancel := context.WithTimeout(parent, s.requestTimeout)
		defer cancel()

		started := time.Now()
		callErr := s.dbCircuit.Execute(func() error {
			var innerErr error
			result, innerErr = s.repo.GetTransaction(timeoutCtx, transactionID)
			return innerErr
		})
		metrics.ObserveDB(s.metric, "get_transaction", started, callErr)
		return callErr
	})
	if errors.Is(err, repository.ErrNotFound) {
		return model.Transaction{}, NewAppError(http.StatusNotFound, "transaction not found", err)
	}
	if errors.Is(err, protection.ErrCircuitOpen) {
		return model.Transaction{}, NewAppError(http.StatusServiceUnavailable, "database unavailable (circuit open)", err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return model.Transaction{}, NewAppError(http.StatusGatewayTimeout, "database timeout", err)
	}
	if err != nil {
		return model.Transaction{}, NewAppError(http.StatusInternalServerError, "failed to get transaction", err)
	}

	_ = s.cache.SetTransaction(ctx, result)
	return result, nil
}

func (s *OptimizedService) GetBalance(ctx context.Context, userID int64) (model.UserBalance, *AppError) {
	if userID <= 0 {
		return model.UserBalance{}, NewAppError(http.StatusBadRequest, "user id must be > 0", nil)
	}

	if value, hit, err := s.cache.GetBalance(ctx, userID); err == nil && hit {
		s.metric.CacheOperationsTotal.WithLabelValues("hit", "balance").Inc()
		return value, nil
	} else {
		s.metric.CacheOperationsTotal.WithLabelValues("miss", "balance").Inc()
		if err != nil {
			s.metric.CacheOperationsTotal.WithLabelValues("error", "balance").Inc()
		}
	}

	var result model.UserBalance
	err := protection.Retry(ctx, s.retryAttempts, s.retryBackoff, func(parent context.Context) error {
		timeoutCtx, cancel := context.WithTimeout(parent, s.requestTimeout)
		defer cancel()

		started := time.Now()
		callErr := s.dbCircuit.Execute(func() error {
			var innerErr error
			result, innerErr = s.repo.GetUserBalance(timeoutCtx, userID)
			return innerErr
		})
		metrics.ObserveDB(s.metric, "get_balance", started, callErr)
		return callErr
	})
	if errors.Is(err, repository.ErrNotFound) {
		return model.UserBalance{}, NewAppError(http.StatusNotFound, "user balance not found", err)
	}
	if errors.Is(err, protection.ErrCircuitOpen) {
		return model.UserBalance{}, NewAppError(http.StatusServiceUnavailable, "database unavailable (circuit open)", err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return model.UserBalance{}, NewAppError(http.StatusGatewayTimeout, "database timeout", err)
	}
	if err != nil {
		return model.UserBalance{}, NewAppError(http.StatusInternalServerError, "failed to get balance", err)
	}

	_ = s.cache.SetBalance(ctx, result)
	return result, nil
}

func (s *OptimizedService) inspectQueueDepth() (int, error) {
	var depth int
	err := s.queueCircuit.Execute(func() error {
		value, err := s.queue.QueueDepth()
		if err != nil {
			return err
		}
		depth = value
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.metric.QueueDepth.Set(float64(depth))
	return depth, nil
}
