package handlers

import (
	"errors"
	"net/http"
	"strings"
	"unicode"

	"github.com/tkalexx/internal/luhn"
	"github.com/tkalexx/internal/middleware"
	"github.com/tkalexx/internal/models"
	"github.com/tkalexx/internal/storage"
)

// UploadOrder принимает номер заказа для расчёта начислений
func (a *API) UploadOrder(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	body, err := readBody(r)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	number := strings.TrimSpace(string(body))
	if number == "" || !isDigits(number) {
		http.Error(w, "invalid order number", http.StatusUnprocessableEntity)
		return
	}
	if !luhn.Valid(number) {
		http.Error(w, "invalid order number", http.StatusUnprocessableEntity)
		return
	}

	err = a.store.CreateOrder(r.Context(), userID, number)
	switch {
	case errors.Is(err, storage.ErrOrderExistsOwn):
		w.WriteHeader(http.StatusOK)
	case errors.Is(err, storage.ErrOrderExistsOther):
		http.Error(w, "order already uploaded by another user", http.StatusConflict)
	case err != nil:
		http.Error(w, "internal error", http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusAccepted)
	}
}

// ListOrders возвращает список заказов текущего пользователя
func (a *API) ListOrders(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	orders, err := a.store.GetOrdersByUser(r.Context(), userID)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if len(orders) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	resp := make([]models.OrderResponse, 0, len(orders))
	for _, o := range orders {
		resp = append(resp, models.OrderResponse{
			Number:     o.Number,
			Status:     o.Status,
			Accrual:    o.Accrual,
			UploadedAt: o.UploadedAt,
		})
	}
	a.writeJSON(w, http.StatusOK, resp)
}

func isDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
