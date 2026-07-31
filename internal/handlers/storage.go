package handlers

import (
	"context"

	"github.com/tkalexx/internal/models"
)

type Storage interface {
	CreateUser(ctx context.Context, login, passwordHash string) (int64, error)
	GetUserByLogin(ctx context.Context, login string) (*models.User, error)
	GetUserByID(ctx context.Context, id int64) (*models.User, error)

	CreateOrder(ctx context.Context, userID int64, number string) error
	GetOrdersByUser(ctx context.Context, userID int64) ([]models.Order, error)

	Withdraw(ctx context.Context, userID int64, orderNumber string, sum float64) error
	GetWithdrawalsByUser(ctx context.Context, userID int64) ([]models.Withdrawal, error)
}
