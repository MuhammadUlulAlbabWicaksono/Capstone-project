package protection

import (
	"errors"
	"sync"
	"time"
)

var ErrCircuitOpen = errors.New("circuit breaker is open")

type circuitState string

const (
	stateClosed   circuitState = "closed"
	stateOpen     circuitState = "open"
	stateHalfOpen circuitState = "half_open"
)

type CircuitBreaker struct {
	mu sync.Mutex

	name string

	state circuitState

	failureCount int
	successCount int

	failureThreshold int
	halfOpenSuccess  int
	openTimeout      time.Duration

	openedAt time.Time
}

func NewCircuitBreaker(name string, failureThreshold int, halfOpenSuccess int, openTimeout time.Duration) *CircuitBreaker {
	if failureThreshold <= 0 {
		failureThreshold = 10
	}
	if halfOpenSuccess <= 0 {
		halfOpenSuccess = 3
	}
	if openTimeout <= 0 {
		openTimeout = 5 * time.Second
	}

	return &CircuitBreaker{
		name:             name,
		state:            stateClosed,
		failureThreshold: failureThreshold,
		halfOpenSuccess:  halfOpenSuccess,
		openTimeout:      openTimeout,
	}
}

func (cb *CircuitBreaker) Execute(fn func() error) error {
	if !cb.allow() {
		return ErrCircuitOpen
	}

	err := fn()
	cb.report(err)
	return err
}

func (cb *CircuitBreaker) Name() string {
	return cb.name
}

func (cb *CircuitBreaker) State() string {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return string(cb.state)
}

func (cb *CircuitBreaker) allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	now := time.Now()
	switch cb.state {
	case stateOpen:
		if now.Sub(cb.openedAt) >= cb.openTimeout {
			cb.state = stateHalfOpen
			cb.failureCount = 0
			cb.successCount = 0
			return true
		}
		return false
	default:
		return true
	}
}

func (cb *CircuitBreaker) report(err error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err == nil {
		switch cb.state {
		case stateHalfOpen:
			cb.successCount++
			if cb.successCount >= cb.halfOpenSuccess {
				cb.state = stateClosed
				cb.failureCount = 0
				cb.successCount = 0
			}
		case stateClosed:
			cb.failureCount = 0
		}
		return
	}

	switch cb.state {
	case stateHalfOpen:
		cb.state = stateOpen
		cb.openedAt = time.Now()
		cb.failureCount = 0
		cb.successCount = 0
	case stateClosed:
		cb.failureCount++
		if cb.failureCount >= cb.failureThreshold {
			cb.state = stateOpen
			cb.openedAt = time.Now()
			cb.failureCount = 0
			cb.successCount = 0
		}
	}
}
