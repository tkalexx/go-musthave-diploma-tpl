package accrual

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/tkalexx/internal/models"
)

const (
	defaultPollInterval = 2 * time.Second
	batchSize           = 10
	poolSize            = 5
)

// OrderStore описывает операции хранилища, нужные воркеру начислений
type OrderStore interface {
	GetUnprocessedOrders(ctx context.Context, limit int) ([]models.Order, error)
	UpdateOrderFromAccrual(ctx context.Context, number, status string, accrual *float64) error
}

// Worker периодически опрашивает систему расчёта и обновляет статусы заказов
type Worker struct {
	store    OrderStore
	client   *Client
	interval time.Duration
	poolSize int
	log      *slog.Logger
}

// NewWorker создаёт воркер обработки заказов
func NewWorker(store OrderStore, client *Client) *Worker {
	return &Worker{
		store:    store,
		client:   client,
		interval: defaultPollInterval,
		poolSize: poolSize,
		log:      slog.Default().With(slog.String("component", "accrual_worker")),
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
	orders, err := w.store.GetUnprocessedOrders(ctx, batchSize)
	if err != nil {
		w.log.Error("get unprocessed orders", slog.Any("err", err))
		return
	}
	if len(orders) == 0 {
		return
	}

	batchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan models.Order)
	var (
		wg     sync.WaitGroup
		rateMu sync.Mutex
		rate   *ErrTooManyRequests
	)

	workers := w.poolSize
	if workers > len(orders) {
		workers = len(orders)
	}

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for order := range jobs {
				if err := w.processOrder(batchCtx, order); err != nil {
					var rateLimit *ErrTooManyRequests
					if errors.As(err, &rateLimit) {
						rateMu.Lock()
						if rate == nil {
							rate = rateLimit
							cancel()
						}
						rateMu.Unlock()
						return
					}
					if errors.Is(err, ErrOrderNotRegistered) || errors.Is(err, context.Canceled) {
						continue
					}
					w.log.Error("process order",
						slog.String("order", order.Number),
						slog.Any("err", err),
					)
				}
			}
		}()
	}

	go func() {
		defer close(jobs)
		for _, order := range orders {
			select {
			case <-batchCtx.Done():
				return
			case jobs <- order:
			}
		}
	}()

	wg.Wait()

	if rate != nil {
		w.log.Warn("rate limited, pausing workers",
			slog.Duration("retry_after", rate.RetryAfter),
		)
		select {
		case <-ctx.Done():
		case <-time.After(rate.RetryAfter):
		}
	}
}

func (w *Worker) processOrder(ctx context.Context, order models.Order) error {
	info, err := w.client.GetOrder(ctx, order.Number)
	if err != nil {
		return err
	}

	status, accrual := mapAccrualStatus(info)
	return w.store.UpdateOrderFromAccrual(ctx, order.Number, status, accrual)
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
