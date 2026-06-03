package database

import (
	"fmt"
	"log"
	"time"

	"borsa-oyunu/internal/engine"
)

// TimescaleDBEnabled pg_extension ile algılanır (time_bucket kullanımı için).
var TimescaleDBEnabled bool

// DetectTimescaleExtension bağlantı sonrası çağrılır.
func DetectTimescaleExtension() {
	TimescaleDBEnabled = false
	if DB == nil {
		return
	}
	var ok bool
	err := DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM pg_extension WHERE extname = 'timescaledb')`).Scan(&ok)
	if err != nil {
		log.Printf("TimescaleDB algılama: %v", err)
		return
	}
	TimescaleDBEnabled = ok
	if ok {
		fmt.Println("✅ TimescaleDB eklentisi algılandı (1 dk mum: time_bucket).")
	}
}

// CandleBar 1 dakikalık OHLCV (API / Chart.js).
type CandleBar struct {
	Bucket      string  `json:"bucket"`
	Symbol      string  `json:"symbol"`
	OpenPrice   float64 `json:"open_price"`
	HighPrice   float64 `json:"high_price"`
	LowPrice    float64 `json:"low_price"`
	ClosePrice  float64 `json:"close_price"`
	TotalVolume int64   `json:"total_volume"`
}

// GetCandles1Minute son limit mumu kronolojik sırayla (eskiden yeniye) döner.
func GetCandles1Minute(symbol string, limit int) ([]CandleBar, error) {
	if DB == nil {
		return nil, fmt.Errorf("veri tabanı bağlı değil")
	}
	symbol = engine.NormalizeSymbol(symbol)
	if symbol == "" {
		return nil, fmt.Errorf("symbol zorunlu")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}

	var bucketExpr string
	if TimescaleDBEnabled {
		bucketExpr = `time_bucket('1 minute', time)`
	} else {
		bucketExpr = `date_trunc('minute', time)`
	}

	// first()/last() yerine array_agg: tüm Postgres + Timescale uyumu
	q := fmt.Sprintf(`
		SELECT
			sub.bucket,
			sub.symbol,
			(array_agg(sub.price ORDER BY sub.time ASC))[1]::float8 AS open_price,
			MAX(sub.price)::float8 AS high_price,
			MIN(sub.price)::float8 AS low_price,
			(array_agg(sub.price ORDER BY sub.time DESC))[1]::float8 AS close_price,
			SUM(sub.volume)::bigint AS total_volume
		FROM (
			SELECT %s AS bucket, time, symbol, price, volume
			FROM trades_tick
			WHERE symbol = $1
		) AS sub
		GROUP BY sub.bucket, sub.symbol
		ORDER BY sub.bucket DESC
		LIMIT $2`, bucketExpr)

	rows, err := DB.Query(q, symbol, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CandleBar
	for rows.Next() {
		var c CandleBar
		var bucket time.Time
		if err := rows.Scan(&bucket, &c.Symbol, &c.OpenPrice, &c.HighPrice, &c.LowPrice, &c.ClosePrice, &c.TotalVolume); err != nil {
			return nil, err
		}
		c.Bucket = bucket.UTC().Format(time.RFC3339)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Eskiden yeniye (grafik sol→sağ)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}
