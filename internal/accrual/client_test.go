package accrual

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tkalexx/internal/models"
)

func TestClientGetOrderOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/orders/123" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"order":"123","status":"PROCESSED","accrual":500}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	info, err := client.GetOrder(context.Background(), "123")
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	if info.Status != StatusProcessed || info.Accrual == nil || *info.Accrual != 500 {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestClientGetOrderNoContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL).GetOrder(context.Background(), "1")
	if err != ErrOrderNotRegistered {
		t.Fatalf("expected ErrOrderNotRegistered, got %v", err)
	}
}

func TestClientGetOrderTooManyRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL).GetOrder(context.Background(), "1")
	rate, ok := err.(*ErrTooManyRequests)
	if !ok {
		t.Fatalf("expected ErrTooManyRequests, got %v", err)
	}
	if rate.RetryAfter != 30*time.Second {
		t.Fatalf("unexpected retry after: %s", rate.RetryAfter)
	}
}

func TestMapAccrualStatus(t *testing.T) {
	accrual := 10.5
	tests := []struct {
		status string
		want   string
	}{
		{StatusRegistered, models.OrderStatusProcessing},
		{StatusProcessing, models.OrderStatusProcessing},
		{StatusInvalid, models.OrderStatusInvalid},
		{StatusProcessed, models.OrderStatusProcessed},
	}
	for _, tt := range tests {
		got, _ := mapAccrualStatus(&OrderInfo{Status: tt.status, Accrual: &accrual})
		if got != tt.want {
			t.Fatalf("status %s -> %s, want %s", tt.status, got, tt.want)
		}
	}
}
