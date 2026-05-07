package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"bank-rendra-capstone/internal/model"
)

type RedisCache struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedisCache(addr, password string, db int, ttl time.Duration) *RedisCache {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	return &RedisCache{client: client, ttl: ttl}
}

func (c *RedisCache) Close() error {
	return c.client.Close()
}

func (c *RedisCache) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

func (c *RedisCache) TransactionKey(id string) string {
	return fmt.Sprintf("tx:%s", id)
}

func (c *RedisCache) BalanceKey(userID int64) string {
	return fmt.Sprintf("balance:%d", userID)
}

func (c *RedisCache) GetTransaction(ctx context.Context, id string) (model.Transaction, bool, error) {
	value, err := c.client.Get(ctx, c.TransactionKey(id)).Result()
	if errors.Is(err, redis.Nil) {
		return model.Transaction{}, false, nil
	}
	if err != nil {
		return model.Transaction{}, false, err
	}

	var tx model.Transaction
	if err := json.Unmarshal([]byte(value), &tx); err != nil {
		return model.Transaction{}, false, err
	}
	return tx, true, nil
}

func (c *RedisCache) SetTransaction(ctx context.Context, tx model.Transaction) error {
	payload, err := json.Marshal(tx)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, c.TransactionKey(tx.ID), payload, c.ttl).Err()
}

func (c *RedisCache) GetBalance(ctx context.Context, userID int64) (model.UserBalance, bool, error) {
	value, err := c.client.Get(ctx, c.BalanceKey(userID)).Result()
	if errors.Is(err, redis.Nil) {
		return model.UserBalance{}, false, nil
	}
	if err != nil {
		return model.UserBalance{}, false, err
	}

	var balance model.UserBalance
	if err := json.Unmarshal([]byte(value), &balance); err != nil {
		return model.UserBalance{}, false, err
	}
	return balance, true, nil
}

func (c *RedisCache) SetBalance(ctx context.Context, bal model.UserBalance) error {
	payload, err := json.Marshal(bal)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, c.BalanceKey(bal.UserID), payload, c.ttl).Err()
}
