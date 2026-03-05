package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus"

	"bank-rendra-capstone/internal/metrics"
	"bank-rendra-capstone/internal/middleware"
	"bank-rendra-capstone/internal/model"
	"bank-rendra-capstone/internal/service"
)

type RouterInput struct {
	Service     service.TransactionService
	Metrics     *metrics.Metrics
	Registry    *prometheus.Registry
	Log         *slog.Logger
	Mode        string
	RateLimiter *middleware.RateLimiter
}

func NewRouter(input RouterInput) http.Handler {
	mux := http.NewServeMux()

	mux.Handle("/health", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "mode": input.Mode})
	}))

	mux.Handle("/metrics", metrics.Handler(input.Registry))

	mux.Handle("/transactions", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Message: "method not allowed"})
			return
		}

		var req model.CreateTransactionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Message: "invalid json body"})
			return
		}

		response, code, appErr := input.Service.CreateTransaction(r.Context(), req)
		if appErr != nil {
			writeJSON(w, appErr.StatusCode, model.ErrorResponse{Message: appErr.Message})
			return
		}
		writeJSON(w, code, response)
	}))

	mux.Handle("/transactions/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Message: "method not allowed"})
			return
		}

		id := strings.TrimPrefix(r.URL.Path, "/transactions/")
		tx, appErr := input.Service.GetTransaction(r.Context(), id)
		if appErr != nil {
			writeJSON(w, appErr.StatusCode, model.ErrorResponse{Message: appErr.Message})
			return
		}
		writeJSON(w, http.StatusOK, tx)
	}))

	mux.Handle("/users/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, model.ErrorResponse{Message: "method not allowed"})
			return
		}

		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) != 3 || parts[0] != "users" || parts[2] != "balance" {
			writeJSON(w, http.StatusNotFound, model.ErrorResponse{Message: "route not found"})
			return
		}

		userID, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, model.ErrorResponse{Message: "invalid user id"})
			return
		}

		balance, appErr := input.Service.GetBalance(r.Context(), userID)
		if appErr != nil {
			writeJSON(w, appErr.StatusCode, model.ErrorResponse{Message: appErr.Message})
			return
		}
		writeJSON(w, http.StatusOK, balance)
	}))

	var h http.Handler = mux

	if strings.EqualFold(input.Mode, "optimized") && input.RateLimiter != nil {
		h = input.RateLimiter.Middleware(map[string]struct{}{
			"/health":  {},
			"/metrics": {},
		})(h)
	}

	h = middleware.Trace(h)
	h = middleware.Logging(input.Log)(h)
	h = metrics.Middleware(input.Metrics)(h)
	h = middleware.Recover(input.Log)(h)

	return h
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}
