package accrual

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/tkalexx/internal/models"
)

type workerStore struct {
	mu      sync.Mutex
	orders  []models.Order
	updates []string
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

func TestWorkerPoolHandlesRateLimit(t *testing.T) {
	var calls atomicCounter
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.inc()
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	orders := make([]models.Order, 8)
	for i := range orders {
		orders[i] = models.Order{Number: string(rune('a' + i)), Status: models.OrderStatusNew}
	}
	store := &workerStore{orders: orders}
	w := NewWorker(store, NewClient(srv.URL))
	w.poolSize = 4

	start := time.Now()
	w.processBatch(context.Background())
	elapsed := time.Since(start)

	if elapsed < time.Second {
		t.Fatalf("expected pause for Retry-After, elapsed %s", elapsed)
	}
	if calls.get() == 0 {
		t.Fatal("expected at least one accrual call")
	}
}

type atomicCounter struct {
	mu sync.Mutex
	n  int
}

func (c *atomicCounter) inc() {
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
}

func (c *atomicCounter) get() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}
