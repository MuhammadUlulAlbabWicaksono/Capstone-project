package service

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"bank-rendra-capstone/internal/metrics"
	"bank-rendra-capstone/internal/model"
	"bank-rendra-capstone/internal/repository"
)

type BaselineService struct {
	repo       *repository.PostgresRepository
	readDelay  time.Duration
	writeDelay time.Duration
	metrics    *metrics.Metrics
}

func NewBaselineService(repo *repository.PostgresRepository, readDelay, writeDelay time.Duration, m *metrics.Metrics) *BaselineService {
	return &BaselineService{
		repo:       repo,
		readDelay:  readDelay,
		writeDelay: writeDelay,
		metrics:    m,
	}
}

func (s *BaselineService) CreateTransaction(ctx context.Context, req model.CreateTransactionRequest) (model.CreateTransactionResponse, int, *AppError) {
	if err := ValidateCreateTransaction(req); err != nil {
		return model.CreateTransactionResponse{}, 0, err
	}

	if s.writeDelay > 0 {
		time.Sleep(s.writeDelay)
	}

	txID := uuid.NewString()
	started := time.Now()
	tx, err := s.repo.ProcessTransaction(ctx, txID, req.UserID, req.Amount)
	metrics.ObserveDB(s.metrics, "process_transaction", started, err)
	if err != nil {
		return model.CreateTransactionResponse{}, 0, NewAppError(http.StatusInternalServerError, "failed to create transaction", err)
	}

	return model.CreateTransactionResponse{TransactionID: tx.ID, Status: tx.Status}, http.StatusCreated, nil
}

func (s *BaselineService) GetTransaction(ctx context.Context, transactionID string) (model.Transaction, *AppError) {
	if transactionID == "" {
		return model.Transaction{}, NewAppError(http.StatusBadRequest, "transaction id is required", nil)
	}
	if s.readDelay > 0 {
		time.Sleep(s.readDelay)
	}

	started := time.Now()
	tx, err := s.repo.GetTransaction(ctx, transactionID)
	metrics.ObserveDB(s.metrics, "get_transaction", started, err)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Transaction{}, NewAppError(http.StatusNotFound, "transaction not found", err)
	}
	if err != nil {
		return model.Transaction{}, NewAppError(http.StatusInternalServerError, "failed to get transaction", err)
	}
	return tx, nil
}

func (s *BaselineService) GetBalance(ctx context.Context, userID int64) (model.UserBalance, *AppError) {
	if userID <= 0 {
		return model.UserBalance{}, NewAppError(http.StatusBadRequest, "user id must be > 0", nil)
	}
	if s.readDelay > 0 {
		time.Sleep(s.readDelay)
	}

	started := time.Now()
	balance, err := s.repo.GetUserBalance(ctx, userID)
	metrics.ObserveDB(s.metrics, "get_balance", started, err)
	if errors.Is(err, repository.ErrNotFound) {
		return model.UserBalance{}, NewAppError(http.StatusNotFound, "user balance not found", err)
	}
	if err != nil {
		return model.UserBalance{}, NewAppError(http.StatusInternalServerError, "failed to get balance", err)
	}

	return balance, nil
}
