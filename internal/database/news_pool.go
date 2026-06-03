package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"borsa-oyunu/internal/aifundamentals"
	"borsa-oyunu/internal/ainews"
)

func ensureNewsTables() {
	if DB == nil {
		return
	}
	_, err := DB.Exec(`
CREATE TABLE IF NOT EXISTS news_pool (
	id BIGSERIAL PRIMARY KEY,
	batch_id TEXT NOT NULL,
	headline TEXT NOT NULL,
	lead_text TEXT NOT NULL DEFAULT '',
	sectors JSONB NOT NULL DEFAULT '[]',
	impacts JSONB NOT NULL,
	raw_item JSONB,
	source_model VARCHAR(80) NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	consumed_at TIMESTAMPTZ
)`)
	if err != nil {
		log.Fatal("❌ news_pool: ", err)
	}
	_, err = DB.Exec(`CREATE INDEX IF NOT EXISTS news_pool_pending ON news_pool (consumed_at) WHERE consumed_at IS NULL`)
	if err != nil {
		log.Fatal("❌ news_pool indeks: ", err)
	}
	_, err = DB.Exec(`
CREATE TABLE IF NOT EXISTS news_broadcasts (
	id BIGSERIAL PRIMARY KEY,
	pool_id BIGINT NOT NULL REFERENCES news_pool(id) ON DELETE CASCADE,
	headline TEXT NOT NULL,
	lead_text TEXT NOT NULL DEFAULT '',
	impacts JSONB NOT NULL,
	broadcast_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
)`)
	if err != nil {
		log.Fatal("❌ news_broadcasts: ", err)
	}
	_, err = DB.Exec(`CREATE INDEX IF NOT EXISTS news_broadcasts_time ON news_broadcasts (broadcast_at DESC)`)
	if err != nil {
		log.Fatal("❌ news_broadcasts indeks: ", err)
	}
}

// NewsImpact yayın ve fiyat şoku için normalize edilmiş etki.
type NewsImpact struct {
	Symbol string  `json:"symbol"`
	Impact float64 `json:"impact"`
}

func parseNewsImpactsBytes(b []byte) []NewsImpact {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	var direct []NewsImpact
	if err := json.Unmarshal(b, &direct); err == nil {
		return direct
	}
	var one NewsImpact
	if err := json.Unmarshal(b, &one); err == nil && strings.TrimSpace(one.Symbol) != "" {
		return []NewsImpact{one}
	}
	var raw []map[string]interface{}
	if err := json.Unmarshal(b, &raw); err != nil {
		snip := string(b)
		if len(snip) > 220 {
			snip = snip[:220] + "…"
		}
		log.Printf("⚠️ news impacts JSON ayrıştırılamadı: %v (snip: %q)", err, snip)
		return nil
	}
	out := make([]NewsImpact, 0, len(raw))
	for _, m := range raw {
		sym, _ := m["symbol"].(string)
		sym = strings.TrimSpace(sym)
		if sym == "" {
			continue
		}
		imp := newsImpactFloatFromMap(m, "impact", "drift", "pct", "delta")
		out = append(out, NewsImpact{Symbol: sym, Impact: imp})
	}
	return out
}

func newsImpactFloatFromMap(m map[string]interface{}, keys ...string) float64 {
	for _, k := range keys {
		v, ok := m[k]
		if !ok {
			continue
		}
		switch x := v.(type) {
		case float64:
			return x
		case json.Number:
			f, err := x.Float64()
			if err == nil {
				return f
			}
		case int:
			return float64(x)
		case int64:
			return float64(x)
		case string:
			f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
			if err == nil {
				return f
			}
		}
	}
	return 0
}

// NewsFlashPayload WebSocket + HTTP API için.
type NewsFlashPayload struct {
	PoolID   int64        `json:"pool_id"`
	Headline string       `json:"headline"`
	Lead     string       `json:"lead"`
	Impacts  []NewsImpact `json:"impacts"`
	Time     string       `json:"time"`
}

// InsertNewsPoolBatch toplu haberleri havuza yazar (tek batch_id).
func InsertNewsPoolBatch(batchID string, model string, items []ainews.PoolItem) error {
	if DB == nil {
		return errors.New("veri tabanı bağlı değil")
	}
	if batchID == "" {
		return fmt.Errorf("batch_id gerekli")
	}
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, it := range items {
		sectors, _ := json.Marshal(it.Sectors)
		impacts, _ := json.Marshal(it.Impacts)
		raw := it.Raw
		if len(raw) == 0 {
			raw = []byte("{}")
		}
		_, err = tx.Exec(`
INSERT INTO news_pool (batch_id, headline, lead_text, sectors, impacts, raw_item, source_model)
VALUES ($1, $2, $3, $4::jsonb, $5::jsonb, $6::jsonb, $7)`,
			batchID, it.Headline, it.Lead, sectors, impacts, raw, model,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ConsumeRandomNewsFromPool kullanılmamış bir haber seçer, işaretler, yayın kaydı açar.
func ConsumeRandomNewsFromPool() (*NewsFlashPayload, error) {
	if DB == nil {
		return nil, nil
	}
	tx, err := DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var id int64
	var headline, lead string
	var impactsBytes []byte
	err = tx.QueryRow(`
SELECT id, headline, lead_text, impacts FROM news_pool
WHERE consumed_at IS NULL
ORDER BY RANDOM()
LIMIT 1
FOR UPDATE SKIP LOCKED`).Scan(&id, &headline, &lead, &impactsBytes)
	if errors.Is(err, sql.ErrNoRows) {
		_ = tx.Rollback()
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec(`UPDATE news_pool SET consumed_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec(
		`INSERT INTO news_broadcasts (pool_id, headline, lead_text, impacts) VALUES ($1, $2, $3, $4::jsonb)`,
		id, headline, lead, impactsBytes,
	)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	impacts := parseNewsImpactsBytes(impactsBytes)

	return &NewsFlashPayload{
		PoolID:   id,
		Headline: headline,
		Lead:     lead,
		Impacts:  impacts,
		Time:     time.Now().UTC().Format(time.RFC3339Nano),
	}, nil
}

// ListRecentNewsBroadcasts son N yayını döner (arayüz ilk yükleme).
func ListRecentNewsBroadcasts(limit int) ([]NewsFlashPayload, error) {
	if DB == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := DB.Query(`
SELECT b.pool_id, b.headline, b.lead_text, b.impacts, b.broadcast_at
FROM news_broadcasts b
ORDER BY b.broadcast_at DESC
LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []NewsFlashPayload
	for rows.Next() {
		var poolID int64
		var headline, lead string
		var impactsBytes []byte
		var t time.Time
		if err := rows.Scan(&poolID, &headline, &lead, &impactsBytes, &t); err != nil {
			return nil, err
		}
		impacts := parseNewsImpactsBytes(impactsBytes)
		out = append(out, NewsFlashPayload{
			PoolID:   poolID,
			Headline: headline,
			Lead:     lead,
			Impacts:  impacts,
			Time:     t.UTC().Format(time.RFC3339Nano),
		})
	}
	return out, rows.Err()
}

// RunNewsPoolFillLoop günde 1–2 kez (env ile) havuzu Gemini ile doldurur.
func RunNewsPoolFillLoop(interval time.Duration) {
	if DB == nil {
		return
	}
	cfg := aifundamentals.ConfigFromEnv()
	if cfg.APIKey == "" {
		log.Println("ℹ️  Haber havuzu: BORSA_GEMINI_API_KEY yok — toplu üretim atlanıyor.")
		return
	}
	if interval < 6*time.Hour {
		interval = 6 * time.Hour
	}
	log.Printf("📰 Haber havuzu (toplu AI): her %s bir kez üretim.", interval)

	ctx := context.Background()
	time.AfterFunc(45*time.Second, func() { fillNewsPoolOnce(ctx, cfg) })

	t := time.NewTicker(interval)
	defer t.Stop()
	for range t.C {
		fillNewsPoolOnce(ctx, cfg)
	}
}

func fillNewsPoolOnce(ctx context.Context, cfg aifundamentals.Config) {
	items, raw, err := ainews.FetchNewsPoolBatch(ctx, cfg)
	if err != nil {
		log.Printf("haber havuzu AI: %v", err)
		return
	}
	batchID := time.Now().UTC().Format("20060102T150405") + "-" + fmt.Sprintf("%x", time.Now().UnixNano()%0xffff)
	model := cfg.Model
	if err := InsertNewsPoolBatch(batchID, model, items); err != nil {
		log.Printf("haber havuzu DB: %v (raw len=%d)", err, len(raw))
		return
	}
	log.Printf("📰 Haber havuzu: %d satır eklendi (batch=%s)", len(items), batchID)
}
