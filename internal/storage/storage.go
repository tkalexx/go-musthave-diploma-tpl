package storage

import (
	"context"
	"errors"

	"github.com/tkalexx/internal/models"
)

var (
	ErrLoginTaken        = errors.New("login already taken")
	ErrUserNotFound      = errors.New("user not found")
	ErrOrderExistsOwn    = errors.New("order already uploaded by this user")
	ErrOrderExistsOther  = errors.New("order already uploaded by another user")
	ErrInsufficientFunds = errors.New("insufficient funds")
)

type Storage interface {
	// CreateUser создаёт пользователя и возвращает его ID
	CreateUser(ctx context.Context, login, passwordHash string) (int64, error)
	// GetUserByLogin возвращает пользователя по логину
	GetUserByLogin(ctx context.Context, login string) (*models.User, error)
	// GetUserByID возвращает пользователя по ID
	GetUserByID(ctx context.Context, id int64) (*models.User, error)

	// CreateOrder сохраняет новый заказ со статусом NEW
	CreateOrder(ctx context.Context, userID int64, number string) error
	// GetOrdersByUser возвращает заказы пользователя от новых к старым
	GetOrdersByUser(ctx context.Context, userID int64) ([]models.Order, error)
	// GetUnprocessedOrders возвращает заказы в статусах NEW и PROCESSING
	GetUnprocessedOrders(ctx context.Context, limit int) ([]models.Order, error)
	// UpdateOrderFromAccrual обновляет статус и начисление; при PROCESSED пополняет баланс
	UpdateOrderFromAccrual(ctx context.Context, number, status string, accrual *float64) error

	// Withdraw списывает баллы с баланса пользователя
	Withdraw(ctx context.Context, userID int64, orderNumber string, sum float64) error
	// GetWithdrawalsByUser возвращает списания пользователя от новых к старым
	GetWithdrawalsByUser(ctx context.Context, userID int64) ([]models.Withdrawal, error)

	// Close закрывает соединение с БД
	Close()
}
