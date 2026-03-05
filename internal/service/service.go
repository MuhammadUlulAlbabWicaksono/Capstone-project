package service

import (
	"context"
	"net/http"

	"bank-rendra-capstone/internal/model"
)

type AppError struct {
	StatusCode int
	Message    string
	Err        error
}

func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Message
}

func NewAppError(status int, message string, err error) *AppError {
	return &AppError{StatusCode: status, Message: message, Err: err}
}

type TransactionService interface {
	CreateTransaction(ctx context.Context, req model.CreateTransactionRequest) (model.CreateTransactionResponse, int, *AppError)
	GetTransaction(ctx context.Context, transactionID string) (model.Transaction, *AppError)
	GetBalance(ctx context.Context, userID int64) (model.UserBalance, *AppError)
}

func ValidateCreateTransaction(req model.CreateTransactionRequest) *AppError {
	if req.UserID <= 0 {
		return NewAppError(http.StatusBadRequest, "user_id must be > 0", nil)
	}
	if req.Amount <= 0 {
		return NewAppError(http.StatusBadRequest, "amount must be > 0", nil)
	}
	return nil
}
