package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bank-rendra-capstone/internal/model"
)

var ErrNotFound = errors.New("record not found")

type PostgresRepository struct {
	readDB  *sql.DB
	writeDB *sql.DB
}

func NewPostgresRepository(readDSN, writeDSN string) (*PostgresRepository, error) {
	readDB, err := sql.Open("pgx", readDSN)
	if err != nil {
		return nil, fmt.Errorf("open read db: %w", err)
	}
	readDB.SetMaxOpenConns(80)
	readDB.SetMaxIdleConns(20)
	readDB.SetConnMaxIdleTime(2 * time.Minute)
	readDB.SetConnMaxLifetime(15 * time.Minute)

	writeDB, err := sql.Open("pgx", writeDSN)
	if err != nil {
		_ = readDB.Close()
		return nil, fmt.Errorf("open write db: %w", err)
	}
	writeDB.SetMaxOpenConns(60)
	writeDB.SetMaxIdleConns(20)
	writeDB.SetConnMaxIdleTime(2 * time.Minute)
	writeDB.SetConnMaxLifetime(15 * time.Minute)

	return &PostgresRepository{readDB: readDB, writeDB: writeDB}, nil
}

func (r *PostgresRepository) Ping(ctx context.Context) error {
	if err := r.readDB.PingContext(ctx); err != nil {
		return err
	}
	return r.writeDB.PingContext(ctx)
}

func (r *PostgresRepository) Close() error {
	var firstErr error
	if err := r.readDB.Close(); err != nil {
		firstErr = err
	}
	if err := r.writeDB.Close(); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

func (r *PostgresRepository) ProcessTransaction(ctx context.Context, transactionID string, userID, amount int64) (model.Transaction, error) {
	tx, err := r.writeDB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return model.Transaction{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	status := "success"
	result, err := tx.ExecContext(
		ctx,
		`UPDATE balances
		 SET balance = balance - $1, updated_at = now()
		 WHERE user_id = $2 AND balance >= $1`,
		amount,
		userID,
	)
	if err != nil {
		return model.Transaction{}, fmt.Errorf("update balance: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return model.Transaction{}, fmt.Errorf("rows affected: %w", err)
	}
	if rows == 0 {
		status = "failed_insufficient_funds"
	}

	stored := model.Transaction{}
	err = tx.QueryRowContext(
		ctx,
		`INSERT INTO transactions (id, user_id, amount, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now())
		 ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
		 RETURNING id, user_id, amount, status, created_at, updated_at`,
		transactionID,
		userID,
		amount,
		status,
	).Scan(
		&stored.ID,
		&stored.UserID,
		&stored.Amount,
		&stored.Status,
		&stored.CreatedAt,
		&stored.UpdatedAt,
	)
	if err != nil {
		return model.Transaction{}, fmt.Errorf("insert transaction: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return model.Transaction{}, fmt.Errorf("commit tx: %w", err)
	}

	return stored, nil
}

func (r *PostgresRepository) GetTransaction(ctx context.Context, transactionID string) (model.Transaction, error) {
	result := model.Transaction{}
	err := r.readDB.QueryRowContext(
		ctx,
		`SELECT id, user_id, amount, status, created_at, updated_at
		 FROM transactions
		 WHERE id = $1`,
		transactionID,
	).Scan(
		&result.ID,
		&result.UserID,
		&result.Amount,
		&result.Status,
		&result.CreatedAt,
		&result.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Transaction{}, ErrNotFound
	}
	if err != nil {
		return model.Transaction{}, fmt.Errorf("query transaction: %w", err)
	}
	return result, nil
}

func (r *PostgresRepository) GetUserBalance(ctx context.Context, userID int64) (model.UserBalance, error) {
	result := model.UserBalance{}
	err := r.readDB.QueryRowContext(
		ctx,
		`SELECT user_id, balance, updated_at
		 FROM balances
		 WHERE user_id = $1`,
		userID,
	).Scan(&result.UserID, &result.Balance, &result.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.UserBalance{}, ErrNotFound
	}
	if err != nil {
		return model.UserBalance{}, fmt.Errorf("query balance: %w", err)
	}
	return result, nil
}
