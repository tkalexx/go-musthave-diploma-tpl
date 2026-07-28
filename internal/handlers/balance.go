package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/tkalexx/internal/luhn"
	"github.com/tkalexx/internal/middleware"
	"github.com/tkalexx/internal/models"
	"github.com/tkalexx/internal/storage"
)

// GetBalance возвращает текущий баланс и сумму списаний пользователя
func (a *API) GetBalance(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	user, err := a.store.GetUserByID(r.Context(), userID)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	a.writeJSON(w, http.StatusOK, models.Balance{
		Current:   user.Current,
		Withdrawn: user.Withdrawn,
	})
}

// Withdraw списывает баллы с накопительного счёта
func (a *API) Withdraw(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var req models.WithdrawRequest
	if err := decodeJSON(r, &req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	req.Order = strings.TrimSpace(req.Order)
	if req.Order == "" || !isDigits(req.Order) || !luhn.Valid(req.Order) {
		http.Error(w, "invalid order number", http.StatusUnprocessableEntity)
		return
	}
	if req.Sum <= 0 {
		http.Error(w, "invalid sum", http.StatusUnprocessableEntity)
		return
	}

	err := a.store.Withdraw(r.Context(), userID, req.Order, req.Sum)
	switch {
	case errors.Is(err, storage.ErrInsufficientFunds):
		http.Error(w, "insufficient funds", http.StatusPaymentRequired)
	case err != nil:
		http.Error(w, "internal error", http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusOK)
	}
}

// ListWithdrawals возвращает историю списаний пользователя
func (a *API) ListWithdrawals(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	list, err := a.store.GetWithdrawalsByUser(r.Context(), userID)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if len(list) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	resp := make([]models.WithdrawalResponse, 0, len(list))
	for _, wdr := range list {
		resp = append(resp, models.WithdrawalResponse{
			Order:       wdr.OrderNumber,
			Sum:         wdr.Sum,
			ProcessedAt: wdr.ProcessedAt,
		})
	}
	a.writeJSON(w, http.StatusOK, resp)
}
