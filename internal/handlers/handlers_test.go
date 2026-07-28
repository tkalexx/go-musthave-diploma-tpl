package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/tkalexx/internal/auth"
	"github.com/tkalexx/internal/handlers"
	"github.com/tkalexx/internal/models"
	"github.com/tkalexx/internal/storage"
)

type memStore struct {
	mu          sync.Mutex
	users       map[string]*models.User
	usersByID   map[int64]*models.User
	orders      map[string]models.Order
	withdrawals []models.Withdrawal
	nextID      int64
}

func newMemStore() *memStore {
	return &memStore{
		users:     make(map[string]*models.User),
		usersByID: make(map[int64]*models.User),
		orders:    make(map[string]models.Order),
		nextID:    1,
	}
}

func (m *memStore) CreateUser(_ context.Context, login, passwordHash string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[login]; ok {
		return 0, storage.ErrLoginTaken
	}
	u := &models.User{ID: m.nextID, Login: login, PasswordHash: passwordHash}
	m.nextID++
	m.users[login] = u
	m.usersByID[u.ID] = u
	return u.ID, nil
}

func (m *memStore) GetUserByLogin(_ context.Context, login string) (*models.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[login]
	if !ok {
		return nil, storage.ErrUserNotFound
	}
	cp := *u
	return &cp, nil
}

func (m *memStore) GetUserByID(_ context.Context, id int64) (*models.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.usersByID[id]
	if !ok {
		return nil, storage.ErrUserNotFound
	}
	cp := *u
	return &cp, nil
}

func (m *memStore) CreateOrder(_ context.Context, userID int64, number string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o, ok := m.orders[number]; ok {
		if o.UserID == userID {
			return storage.ErrOrderExistsOwn
		}
		return storage.ErrOrderExistsOther
	}
	m.orders[number] = models.Order{
		Number:     number,
		UserID:     userID,
		Status:     models.OrderStatusNew,
		UploadedAt: time.Now(),
	}
	return nil
}

func (m *memStore) GetOrdersByUser(_ context.Context, userID int64) ([]models.Order, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []models.Order
	for _, o := range m.orders {
		if o.UserID == userID {
			out = append(out, o)
		}
	}
	return out, nil
}

func (m *memStore) GetUnprocessedOrders(context.Context, int) ([]models.Order, error) {
	return nil, nil
}

func (m *memStore) UpdateOrderFromAccrual(context.Context, string, string, *float64) error {
	return nil
}

func (m *memStore) Withdraw(_ context.Context, userID int64, orderNumber string, sum float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.usersByID[userID]
	if !ok {
		return storage.ErrUserNotFound
	}
	if u.Current < sum {
		return storage.ErrInsufficientFunds
	}
	u.Current -= sum
	u.Withdrawn += sum
	m.withdrawals = append(m.withdrawals, models.Withdrawal{
		UserID:      userID,
		OrderNumber: orderNumber,
		Sum:         sum,
		ProcessedAt: time.Now(),
	})
	return nil
}

func (m *memStore) GetWithdrawalsByUser(_ context.Context, userID int64) ([]models.Withdrawal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []models.Withdrawal
	for _, w := range m.withdrawals {
		if w.UserID == userID {
			out = append(out, w)
		}
	}
	return out, nil
}

func (m *memStore) Close() {}

func TestRegisterAndLogin(t *testing.T) {
	store := newMemStore()
	api := handlers.New(store, auth.NewTokenManager("secret"))
	router := api.Router()

	body, _ := json.Marshal(models.Credentials{Login: "user1", Password: "pass"})
	req := httptest.NewRequest(http.MethodPost, "/api/user/register", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("register status = %d", rec.Code)
	}
	if rec.Header().Get("Set-Cookie") == "" {
		t.Fatal("expected auth cookie")
	}

	req = httptest.NewRequest(http.MethodPost, "/api/user/register", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate register status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/user/login", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d", rec.Code)
	}

	bad, _ := json.Marshal(models.Credentials{Login: "user1", Password: "wrong"})
	req = httptest.NewRequest(http.MethodPost, "/api/user/login", bytes.NewReader(bad))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad login status = %d", rec.Code)
	}
}

func TestOrdersAndBalance(t *testing.T) {
	store := newMemStore()
	tokens := auth.NewTokenManager("secret")
	api := handlers.New(store, tokens)
	router := api.Router()

	body, _ := json.Marshal(models.Credentials{Login: "user1", Password: "pass"})
	req := httptest.NewRequest(http.MethodPost, "/api/user/register", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	cookie := rec.Result().Cookies()[0]

	// valid luhn number: 79927398713
	req = httptest.NewRequest(http.MethodPost, "/api/user/orders", bytes.NewBufferString("79927398713"))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("upload status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/user/orders", bytes.NewBufferString("79927398713"))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("reupload own status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/user/orders", bytes.NewBufferString("123"))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid order status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list orders status = %d", rec.Code)
	}

	store.mu.Lock()
	store.usersByID[1].Current = 100
	store.mu.Unlock()

	req = httptest.NewRequest(http.MethodGet, "/api/user/balance", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("balance status = %d", rec.Code)
	}

	wd, _ := json.Marshal(models.WithdrawRequest{Order: "79927398713", Sum: 40})
	req = httptest.NewRequest(http.MethodPost, "/api/user/balance/withdraw", bytes.NewReader(wd))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("withdraw status = %d", rec.Code)
	}

	wd, _ = json.Marshal(models.WithdrawRequest{Order: "79927398713", Sum: 1000})
	req = httptest.NewRequest(http.MethodPost, "/api/user/balance/withdraw", bytes.NewReader(wd))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("insufficient funds status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/user/withdrawals", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("withdrawals status = %d", rec.Code)
	}
}

func TestUnauthorized(t *testing.T) {
	api := handlers.New(newMemStore(), auth.NewTokenManager("secret"))
	router := api.Router()

	req := httptest.NewRequest(http.MethodGet, "/api/user/balance", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestOrderConflictAndEmptyLists(t *testing.T) {
	store := newMemStore()
	tokens := auth.NewTokenManager("secret")
	api := handlers.New(store, tokens)
	router := api.Router()

	reg := func(login string) *http.Cookie {
		body, _ := json.Marshal(models.Credentials{Login: login, Password: "pass"})
		req := httptest.NewRequest(http.MethodPost, "/api/user/register", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Result().Cookies()[0]
	}

	c1 := reg("u1")
	c2 := reg("u2")

	req := httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
	req.AddCookie(c1)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("empty orders: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/user/withdrawals", nil)
	req.AddCookie(c1)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("empty withdrawals: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/user/orders", bytes.NewBufferString("79927398713"))
	req.AddCookie(c1)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("upload: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/user/orders", bytes.NewBufferString("79927398713"))
	req.AddCookie(c2)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("conflict: %d", rec.Code)
	}
}
