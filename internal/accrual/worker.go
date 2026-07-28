package accrual

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/tkalexx/internal/models"
	"github.com/tkalexx/internal/storage"
)

const (
	defaultPollInterval = 2 * time.Second
	batchSize           = 10
)

// Worker периодически опрашивает систему расчёта и обновляет статусы заказов
type Worker struct {
	storage  storage.Storage
	client   *Client
	interval time.Duration
}

func NewWorker(store storage.Storage, client *Client) *Worker {
	return &Worker{
		storage:  store,
		client:   client,
		interval: defaultPollInterval,
	}
}

// Run запускает цикл обработки до отмены контекста
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.processBatch(ctx)
		}
	}
}

func (w *Worker) processBatch(ctx context.Context) {
	orders, err := w.storage.GetUnprocessedOrders(ctx, batchSize)
	if err != nil {
		log.Printf("accrual worker: get orders: %v", err)
		return
	}

	for _, order := range orders {
		if err := w.processOrder(ctx, order); err != nil {
			var rateLimit *ErrTooManyRequests
			if errors.As(err, &rateLimit) {
				log.Printf("accrual worker: rate limited, sleeping %s", rateLimit.RetryAfter)
				select {
				case <-ctx.Done():
					return
				case <-time.After(rateLimit.RetryAfter):
				}
				return
			}
			if errors.Is(err, ErrOrderNotRegistered) {
				continue
			}
			log.Printf("accrual worker: process order %s: %v", order.Number, err)
		}
	}
}

func (w *Worker) processOrder(ctx context.Context, order models.Order) error {
	info, err := w.client.GetOrder(ctx, order.Number)
	if err != nil {
		return err
	}

	status, accrual := mapAccrualStatus(info)
	return w.storage.UpdateOrderFromAccrual(ctx, order.Number, status, accrual)
}

func mapAccrualStatus(info *OrderInfo) (string, *float64) {
	switch info.Status {
	case StatusRegistered:
		return models.OrderStatusProcessing, nil
	case StatusProcessing:
		return models.OrderStatusProcessing, nil
	case StatusInvalid:
		return models.OrderStatusInvalid, nil
	case StatusProcessed:
		return models.OrderStatusProcessed, info.Accrual
	default:
		return models.OrderStatusProcessing, nil
	}
}
