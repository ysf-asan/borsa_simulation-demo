package database

import (
	"fmt"
	"log"
	"time"
)

type TradeOrder struct {
	ID         int64
	UserID     int
	Symbol     string
	Side       string
	OrderType  string
	Quantity   int
	LimitPrice float64
	Leverage   float64
}

func ensureTradeOrdersTables() {
	if DB == nil {
		return
	}
	_, err := DB.Exec(`
CREATE TABLE IF NOT EXISTS trade_orders (
	id BIGSERIAL PRIMARY KEY,
	user_id INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	symbol VARCHAR(10) NOT NULL,
	side VARCHAR(4) NOT NULL,
	order_type VARCHAR(16) NOT NULL,
	quantity INT NOT NULL,
	limit_price NUMERIC(15, 6),
	leverage NUMERIC(8, 3) NOT NULL DEFAULT 1.0,
	status VARCHAR(16) NOT NULL DEFAULT 'FILLED',
	requested_price NUMERIC(15, 6),
	executed_price NUMERIC(15, 6),
	executed_qty INT NOT NULL DEFAULT 0,
	notional NUMERIC(18, 6) NOT NULL DEFAULT 0,
	margin_used NUMERIC(18, 6) NOT NULL DEFAULT 0,
	pnl NUMERIC(18, 6) NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	requested_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	executed_at TIMESTAMPTZ
)`)
	if err != nil {
		log.Fatal("❌ trade_orders tablosu oluşturulamadı: ", err)
	}
	_, err = DB.Exec(`CREATE INDEX IF NOT EXISTS trade_orders_symbol_status ON trade_orders (symbol, status, requested_at DESC)`)
	if err != nil {
		log.Fatal("❌ trade_orders indeksi oluşturulamadı: ", err)
	}
}

func InsertPendingLimitOrder(userID int, symbol, side string, qty int, limitPrice float64, requestedPrice float64) (int64, error) {
	if DB == nil {
		return 0, nil
	}
	var id int64
	err := DB.QueryRow(`
INSERT INTO trade_orders (
	user_id, symbol, side, order_type, quantity, limit_price, leverage, status,
	requested_price, executed_price, executed_qty, notional, margin_used, pnl, note, executed_at
) VALUES ($1,$2,$3,'LIMIT',$4,$5,1.0,'PENDING',$6,NULL,0,0,0,0,'',NULL)
RETURNING id`,
		userID, symbol, side, qty, limitPrice, requestedPrice,
	).Scan(&id)
	return id, err
}

func InsertFilledOrder(userID int, symbol, side, orderType string, qty int, reqPrice, execPrice, notional, marginUsed, leverage float64, note string) error {
	if DB == nil {
		return nil
	}
	_, err := DB.Exec(`
INSERT INTO trade_orders (
	user_id, symbol, side, order_type, quantity, limit_price, leverage, status,
	requested_price, executed_price, executed_qty, notional, margin_used, pnl, note, executed_at
) VALUES ($1,$2,$3,$4,$5,NULL,$6,'FILLED',$7,$8,$9,$10,$11,0,$12,NOW())`,
		userID, symbol, side, orderType, qty, leverage, reqPrice, execPrice, qty, notional, marginUsed, note,
	)
	return err
}

func FetchTriggeredLimitOrders(symbol string, currentPrice float64, maxRows int) ([]TradeOrder, error) {
	if DB == nil {
		return nil, nil
	}
	if maxRows <= 0 {
		maxRows = 20
	}
	rows, err := DB.Query(`
WITH picked AS (
	SELECT id FROM trade_orders
	WHERE symbol = $1
	  AND order_type = 'LIMIT'
	  AND status = 'PENDING'
	  AND (
		(side = 'AL' AND limit_price >= $2::numeric) OR
		(side = 'SAT' AND limit_price <= $2::numeric)
	  )
	ORDER BY requested_at ASC
	LIMIT $3
	FOR UPDATE SKIP LOCKED
)
UPDATE trade_orders t
SET status = 'TRIGGERED'
FROM picked
WHERE t.id = picked.id
RETURNING t.id, t.user_id, t.symbol, t.side, t.order_type, t.quantity, COALESCE(t.limit_price, 0), COALESCE(t.leverage, 1.0)`,
		symbol, currentPrice, maxRows,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TradeOrder
	for rows.Next() {
		var o TradeOrder
		if err := rows.Scan(&o.ID, &o.UserID, &o.Symbol, &o.Side, &o.OrderType, &o.Quantity, &o.LimitPrice, &o.Leverage); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func MarkOrderFilled(orderID int64, execPrice float64, execQty int, notional float64, note string) error {
	if DB == nil {
		return nil
	}
	_, err := DB.Exec(`
UPDATE trade_orders
SET status = 'FILLED',
	executed_price = $2,
	executed_qty = $3,
	notional = $4,
	note = $5,
	executed_at = NOW()
WHERE id = $1`, orderID, execPrice, execQty, notional, note)
	return err
}

func MarkOrderRejected(orderID int64, note string) error {
	if DB == nil {
		return nil
	}
	_, err := DB.Exec(`
UPDATE trade_orders
SET status = 'REJECTED', note = $2, executed_at = NOW()
WHERE id = $1`, orderID, note)
	return err
}

func AdjustUserBalance(userID int, delta float64) (float64, error) {
	if DB == nil {
		return 0, nil
	}
	var bal float64
	if err := DB.QueryRow(`SELECT balance FROM users WHERE id = $1`, userID).Scan(&bal); err != nil {
		return 0, err
	}
	next := bal + delta
	if next < -1e-9 {
		return bal, fmt.Errorf("yetersiz bakiye")
	}
	if _, err := DB.Exec(`UPDATE users SET balance = $1 WHERE id = $2`, next, userID); err != nil {
		return 0, err
	}
	return next, nil
}

func NowUTC() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}
