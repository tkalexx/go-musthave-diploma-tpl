package accrual

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/tkalexx/internal/models"
	"github.com/tkalexx/internal/storage"
)

type workerStore struct {
	mu      sync.Mutex
	orders  []models.Order
	updates []string
}

func (s *workerStore) CreateUser(context.Context, string, string) (int64, error) {
	return 0, nil
}
func (s *workerStore) GetUserByLogin(context.Context, string) (*models.User, error) {
	return nil, storage.ErrUserNotFound
}
func (s *workerStore) GetUserByID(context.Context, int64) (*models.User, error) {
	return nil, storage.ErrUserNotFound
}
func (s *workerStore) CreateOrder(context.Context, int64, string) error { return nil }
func (s *workerStore) GetOrdersByUser(context.Context, int64) ([]models.Order, error) {
	return nil, nil
}
func (s *workerStore) GetUnprocessedOrders(context.Context, int) ([]models.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]models.Order, len(s.orders))
	copy(out, s.orders)
	return out, nil
}
func (s *workerStore) UpdateOrderFromAccrual(_ context.Context, number, status string, _ *float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updates = append(s.updates, number+":"+status)
	return nil
}
func (s *workerStore) Withdraw(context.Context, int64, string, float64) error { return nil }
func (s *workerStore) GetWithdrawalsByUser(context.Context, int64) ([]models.Withdrawal, error) {
	return nil, nil
}
func (s *workerStore) Close() {}

func TestWorkerProcessBatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"order":"1","status":"PROCESSED","accrual":12}`))
	}))
	defer srv.Close()

	store := &workerStore{
		orders: []models.Order{{Number: "1", Status: models.OrderStatusNew}},
	}
	w := NewWorker(store, NewClient(srv.URL))
	w.processBatch(context.Background())

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.updates) != 1 || store.updates[0] != "1:PROCESSED" {
		t.Fatalf("unexpected updates: %v", store.updates)
	}
}

func TestWorkerSkipsUnregistered(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	store := &workerStore{
		orders: []models.Order{{Number: "2", Status: models.OrderStatusNew}},
	}
	w := NewWorker(store, NewClient(srv.URL))
	w.processBatch(context.Background())

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.updates) != 0 {
		t.Fatalf("expected no updates, got %v", store.updates)
	}
}

func TestWorkerRunRespectsCancel(t *testing.T) {
	store := &workerStore{}
	w := NewWorker(store, NewClient("http://127.0.0.1:1"))
	w.interval = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop")
	}
}
