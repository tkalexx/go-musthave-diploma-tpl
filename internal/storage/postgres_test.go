package storage

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"

	"github.com/tkalexx/internal/models"
)

func freePort(t *testing.T) uint32 {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return uint32(port)
}

func openEmbeddedDB(t *testing.T) *Postgres {
	t.Helper()
	port := freePort(t)
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Username("postgres").
		Password("postgres").
		Database("gophermart").
		Version(embeddedpostgres.V16).
		Port(port).
		StartTimeout(60 * time.Second))

	if err := pg.Start(); err != nil {
		t.Fatalf("start embedded postgres: %v", err)
	}
	t.Cleanup(func() { _ = pg.Stop() })

	dsn := fmt.Sprintf("postgresql://postgres:postgres@localhost:%d/gophermart?sslmode=disable", port)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := NewPostgres(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(db.Close)
	return db
}

func TestPostgresUserOrderBalanceFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skip embedded postgres in short mode")
	}
	db := openEmbeddedDB(t)
	ctx := context.Background()

	id, err := db.CreateUser(ctx, "alice", "hash")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.CreateUser(ctx, "alice", "hash")
	if err != ErrLoginTaken {
		t.Fatalf("want ErrLoginTaken, got %v", err)
	}

	user, err := db.GetUserByLogin(ctx, "alice")
	if err != nil || user.ID != id {
		t.Fatalf("GetUserByLogin: %v %+v", err, user)
	}
	user, err = db.GetUserByID(ctx, id)
	if err != nil || user.Login != "alice" {
		t.Fatalf("GetUserByID: %v %+v", err, user)
	}
	if _, err := db.GetUserByLogin(ctx, "missing"); err != ErrUserNotFound {
		t.Fatalf("want ErrUserNotFound, got %v", err)
	}
	if _, err := db.GetUserByID(ctx, 99999); err != ErrUserNotFound {
		t.Fatalf("want ErrUserNotFound, got %v", err)
	}

	if err := db.CreateOrder(ctx, id, "111"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateOrder(ctx, id, "111"); err != ErrOrderExistsOwn {
		t.Fatalf("want ErrOrderExistsOwn, got %v", err)
	}

	bobID, err := db.CreateUser(ctx, "bob", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.CreateOrder(ctx, bobID, "111"); err != ErrOrderExistsOther {
		t.Fatalf("want ErrOrderExistsOther, got %v", err)
	}

	orders, err := db.GetOrdersByUser(ctx, id)
	if err != nil || len(orders) != 1 {
		t.Fatalf("GetOrdersByUser: %v %d", err, len(orders))
	}

	unprocessed, err := db.GetUnprocessedOrders(ctx, 10)
	if err != nil || len(unprocessed) == 0 {
		t.Fatalf("GetUnprocessedOrders: %v %d", err, len(unprocessed))
	}

	accrual := 50.5
	if err := db.UpdateOrderFromAccrual(ctx, "111", models.OrderStatusProcessed, &accrual); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateOrderFromAccrual(ctx, "111", models.OrderStatusProcessed, &accrual); err != nil {
		t.Fatal(err)
	}

	user, _ = db.GetUserByID(ctx, id)
	if user.Current != 50.5 {
		t.Fatalf("current = %v", user.Current)
	}

	if err := db.Withdraw(ctx, id, "222", 20); err != nil {
		t.Fatal(err)
	}
	if err := db.Withdraw(ctx, id, "223", 1000); err != ErrInsufficientFunds {
		t.Fatalf("want ErrInsufficientFunds, got %v", err)
	}
	if err := db.Withdraw(ctx, 99999, "224", 1); err != ErrUserNotFound {
		t.Fatalf("want ErrUserNotFound, got %v", err)
	}

	user, _ = db.GetUserByID(ctx, id)
	if user.Current != 30.5 || user.Withdrawn != 20 {
		t.Fatalf("balance after withdraw: %+v", user)
	}

	list, err := db.GetWithdrawalsByUser(ctx, id)
	if err != nil || len(list) != 1 {
		t.Fatalf("withdrawals: %v %d", err, len(list))
	}

	if err := db.CreateOrder(ctx, id, "333"); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateOrderFromAccrual(ctx, "333", models.OrderStatusInvalid, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateOrderFromAccrual(ctx, "333", models.OrderStatusProcessing, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateOrderFromAccrual(ctx, "333", models.OrderStatusProcessing, nil); err != nil {
		t.Fatal(err)
	}

	empty, err := db.GetOrdersByUser(ctx, bobID)
	if err != nil || len(empty) != 0 {
		t.Fatalf("bob orders: %v %d", err, len(empty))
	}
}
