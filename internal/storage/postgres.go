package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tkalexx/internal/models"
)

// Postgres реализует Storage на постгре через pgxpool
type Postgres struct {
	pool *pgxpool.Pool
}

// NewPostgres создаёт пул соединений и применяет миграции схемы
func NewPostgres(ctx context.Context, dsn string) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	p := &Postgres{pool: pool}
	if err := p.migrate(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return p, nil
}

// Close закрывает пул соединений
func (p *Postgres) Close() {
	p.pool.Close()
}

func (p *Postgres) migrate(ctx context.Context) error {
	const schema = `
CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL PRIMARY KEY,
    login TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    current NUMERIC(20, 2) NOT NULL DEFAULT 0,
    withdrawn NUMERIC(20, 2) NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS orders (
    number TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    status TEXT NOT NULL DEFAULT 'NEW',
    accrual NUMERIC(20, 2),
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_orders_user_id_uploaded_at ON orders (user_id, uploaded_at DESC);
CREATE INDEX IF NOT EXISTS idx_orders_status ON orders (status) WHERE status IN ('NEW', 'PROCESSING');

CREATE TABLE IF NOT EXISTS withdrawals (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    order_number TEXT NOT NULL,
    sum NUMERIC(20, 2) NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_withdrawals_user_id_processed_at ON withdrawals (user_id, processed_at DESC);
`
	_, err := p.pool.Exec(ctx, schema)
	return err
}

// CreateUser создаёт пользователя
func (p *Postgres) CreateUser(ctx context.Context, login, passwordHash string) (int64, error) {
	var id int64
	err := p.pool.QueryRow(ctx,
		`INSERT INTO users (login, password_hash) VALUES ($1, $2) RETURNING id`,
		login, passwordHash,
	).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
			return 0, ErrLoginTaken
		}
		return 0, err
	}
	return id, nil
}

// GetUserByLogin возвращает пользователя по логину
func (p *Postgres) GetUserByLogin(ctx context.Context, login string) (*models.User, error) {
	u := &models.User{}
	err := p.pool.QueryRow(ctx,
		`SELECT id, login, password_hash, current, withdrawn FROM users WHERE login = $1`,
		login,
	).Scan(&u.ID, &u.Login, &u.PasswordHash, &u.Current, &u.Withdrawn)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// GetUserByID возвращает пользователя по ID
func (p *Postgres) GetUserByID(ctx context.Context, id int64) (*models.User, error) {
	u := &models.User{}
	err := p.pool.QueryRow(ctx,
		`SELECT id, login, password_hash, current, withdrawn FROM users WHERE id = $1`,
		id,
	).Scan(&u.ID, &u.Login, &u.PasswordHash, &u.Current, &u.Withdrawn)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// CreateOrder сохраняет заказ
func (p *Postgres) CreateOrder(ctx context.Context, userID int64, number string) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO orders (number, user_id, status) VALUES ($1, $2, $3)`,
		number, userID, models.OrderStatusNew,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
			var existingUserID int64
			qErr := p.pool.QueryRow(ctx, `SELECT user_id FROM orders WHERE number = $1`, number).Scan(&existingUserID)
			if qErr != nil {
				return qErr
			}
			if existingUserID == userID {
				return ErrOrderExistsOwn
			}
			return ErrOrderExistsOther
		}
		return err
	}
	return nil
}

// GetOrdersByUser возвращает заказы пользователя
func (p *Postgres) GetOrdersByUser(ctx context.Context, userID int64) ([]models.Order, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT number, user_id, status, accrual, uploaded_at
		 FROM orders WHERE user_id = $1 ORDER BY uploaded_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []models.Order
	for rows.Next() {
		var o models.Order
		if err := rows.Scan(&o.Number, &o.UserID, &o.Status, &o.Accrual, &o.UploadedAt); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

// GetUnprocessedOrders возвращает незавершённые заказы
func (p *Postgres) GetUnprocessedOrders(ctx context.Context, limit int) ([]models.Order, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT number, user_id, status, accrual, uploaded_at
		 FROM orders
		 WHERE status IN ($1, $2)
		 ORDER BY uploaded_at ASC
		 LIMIT $3`,
		models.OrderStatusNew, models.OrderStatusProcessing, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []models.Order
	for rows.Next() {
		var o models.Order
		if err := rows.Scan(&o.Number, &o.UserID, &o.Status, &o.Accrual, &o.UploadedAt); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

// UpdateOrderFromAccrual атомарно обновляет заказ и при необходимости начисляет баллы
func (p *Postgres) UpdateOrderFromAccrual(ctx context.Context, number, status string, accrual *float64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var (
		userID     int64
		oldStatus  string
		oldAccrual *float64
	)
	err = tx.QueryRow(ctx,
		`SELECT user_id, status, accrual FROM orders WHERE number = $1 FOR UPDATE`,
		number,
	).Scan(&userID, &oldStatus, &oldAccrual)
	if err != nil {
		return err
	}

	// Финальные статусы не перезаписываем
	if oldStatus == models.OrderStatusProcessed || oldStatus == models.OrderStatusInvalid {
		return nil
	}

	_, err = tx.Exec(ctx,
		`UPDATE orders SET status = $1, accrual = $2 WHERE number = $3`,
		status, accrual, number,
	)
	if err != nil {
		return err
	}

	if status == models.OrderStatusProcessed && accrual != nil && *accrual > 0 {
		_, err = tx.Exec(ctx,
			`UPDATE users SET current = current + $1 WHERE id = $2`,
			*accrual, userID,
		)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// Withdraw списывает баллы с баланса
func (p *Postgres) Withdraw(ctx context.Context, userID int64, orderNumber string, sum float64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var current float64
	err = tx.QueryRow(ctx,
		`SELECT current FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}
	if current < sum {
		return ErrInsufficientFunds
	}

	_, err = tx.Exec(ctx,
		`UPDATE users SET current = current - $1, withdrawn = withdrawn + $1 WHERE id = $2`,
		sum, userID,
	)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO withdrawals (user_id, order_number, sum) VALUES ($1, $2, $3)`,
		userID, orderNumber, sum,
	)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// GetWithdrawalsByUser возвращает историю списаний
func (p *Postgres) GetWithdrawalsByUser(ctx context.Context, userID int64) ([]models.Withdrawal, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT user_id, order_number, sum, processed_at
		 FROM withdrawals WHERE user_id = $1 ORDER BY processed_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Withdrawal
	for rows.Next() {
		var w models.Withdrawal
		if err := rows.Scan(&w.UserID, &w.OrderNumber, &w.Sum, &w.ProcessedAt); err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	return list, rows.Err()
}
