package models

import "time"

const (
	OrderStatusNew        = "NEW"
	OrderStatusProcessing = "PROCESSING"
	OrderStatusInvalid    = "INVALID"
	OrderStatusProcessed  = "PROCESSED"
)

type User struct {
	ID           int64
	Login        string
	PasswordHash string
	Current      float64
	Withdrawn    float64
}

type Order struct {
	Number     string
	Status     string
	Accrual    *float64
	UploadedAt time.Time
	UserID     int64
}

// Withdrawal факт списания баллов лояльности
type Withdrawal struct {
	OrderNumber string
	Sum         float64
	ProcessedAt time.Time
	UserID      int64
}

// Balance содержит текущий баланс и сумму списаний пользователя
type Balance struct {
	Current   float64 `json:"current"`
	Withdrawn float64 `json:"withdrawn"`
}

// Credentials описывает пару логин/пароль для регистрации и входа
type Credentials struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// WithdrawRequest описывает запрос на списание баллов
type WithdrawRequest struct {
	Order string  `json:"order"`
	Sum   float64 `json:"sum"`
}

// OrderResponse - представление заказа в ответе
type OrderResponse struct {
	Number     string    `json:"number"`
	Status     string    `json:"status"`
	Accrual    *float64  `json:"accrual,omitempty"`
	UploadedAt time.Time `json:"uploaded_at"`
}

// WithdrawalResponse - представление списания в ответе
type WithdrawalResponse struct {
	Order       string    `json:"order"`
	Sum         float64   `json:"sum"`
	ProcessedAt time.Time `json:"processed_at"`
}
