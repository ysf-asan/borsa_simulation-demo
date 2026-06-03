package api

import (
	"log"
	"time"

	"borsa-oyunu/internal/database"
	"borsa-oyunu/internal/engine"
)

// RunNewsBroadcastLoop havuzdan periyodik rastgele haber yayınlar (WS + fiyat şoku).
func RunNewsBroadcastLoop(interval time.Duration) {
	if database.DB == nil {
		return
	}
	if interval < 2*time.Minute {
		interval = 2 * time.Minute
	}
	log.Printf("📡 Haber yayını: her %s bir kez (havuzdan rastgele).", interval)

	time.AfterFunc(90*time.Second, tickNewsOnce)

	t := time.NewTicker(interval)
	defer t.Stop()
	for range t.C {
		tickNewsOnce()
	}
}

func tickNewsOnce() {
	payload, err := database.ConsumeRandomNewsFromPool()
	if err != nil {
		log.Printf("haber yayını: %v", err)
		return
	}
	if payload == nil {
		return
	}
	impacts := ensureNewsImpactsForEngine(payload.Impacts)
	msg := map[string]interface{}{
		"type":     "NEWS_FLASH",
		"pool_id":  payload.PoolID,
		"headline": payload.Headline,
		"lead":     payload.Lead,
		"time":     payload.Time,
	}
	broadcastToAllClients(msg)
	for _, im := range impacts {
		if p, ok := engine.ApplyPriceImpact(im.Symbol, im.Impact); ok {
			log.Printf("📰 Haber şoku %s: impact=%.3f → %.2f", im.Symbol, im.Impact, p)
		}
	}
}

// Eski havuz satırlarında impact=0 veya geçersiz sembol kalmasın; yayın anında ainews ile aynı mantık.
func ensureNewsImpactsForEngine(in []database.NewsImpact) []database.NewsImpact {
	if len(in) == 0 {
		return []database.NewsImpact{{Symbol: engine.DefaultSymbol, Impact: -0.045}}
	}
	out := make([]database.NewsImpact, 0, len(in))
	for _, im := range in {
		sym := engine.NormalizeSymbol(im.Symbol)
		if _, ok := engine.InstrumentBySymbol(sym); !ok {
			continue
		}
		v := im.Impact
		if v > 0.5 {
			v = 0.5
		}
		if v < -0.5 {
			v = -0.5
		}
		if v > -1e-9 && v < 1e-9 {
			v = 0.035
		}
		out = append(out, database.NewsImpact{Symbol: sym, Impact: v})
	}
	if len(out) == 0 {
		return []database.NewsImpact{{Symbol: engine.DefaultSymbol, Impact: -0.045}}
	}
	return out
}
