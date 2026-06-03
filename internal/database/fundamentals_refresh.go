package database

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"borsa-oyunu/internal/aifundamentals"
	"borsa-oyunu/internal/engine"
)

// RunFundamentalsRefreshLoop periyodik olarak tüm semboller için AI bilançosunu yeniler.
// API anahtarı yoksa veya DB yoksa no-op.
func RunFundamentalsRefreshLoop(interval time.Duration) {
	if DB == nil {
		return
	}
	cfg := aifundamentals.ConfigFromEnv()
	if cfg.APIKey == "" {
		log.Println("ℹ️  AI bilanço döngüsü: BORSA_GEMINI_API_KEY yok — atlanıyor.")
		return
	}
	if interval < 15*time.Minute {
		interval = 15 * time.Minute
	}
	log.Printf("🤖 AI bilanço motoru: her %s bir kez çalışacak (model=%s).", interval, cfg.Model)

	// İlk çalıştırma: sunucu açıldıktan kısa süre sonra
	time.AfterFunc(20*time.Second, func() {
		refreshAllFundamentals(context.Background(), cfg)
	})

	t := time.NewTicker(interval)
	defer t.Stop()
	for range t.C {
		refreshAllFundamentals(context.Background(), cfg)
	}
}

func refreshAllFundamentals(ctx context.Context, cfg aifundamentals.Config) {
	prices := engine.SnapshotPrices()
	list := engine.AllInstruments()
	for _, ins := range list {
		sym := ins.Symbol
		price := ins.InitialPrice
		if p, ok := prices[sym]; ok && p > 0 {
			price = p
		}
		sector := ins.VolatilityNote
		name := ins.Name
		if c, err := GetCompanyBySymbol(sym); err == nil && c != nil {
			if c.Sector != "" {
				sector = c.Sector
			}
			if c.Name != "" {
				name = c.Name
			}
		}

		raw, err := aifundamentals.FetchFundamentalsJSON(ctx, cfg, sym, name, sector, ins.TotalShares, price)
		if err != nil {
			log.Printf("fundamentals AI %s: %v", sym, err)
			if strings.Contains(err.Error(), "429") {
				log.Println("ℹ️  Gemini 429 (kota) — 60s bekleniyor. Model: gemini-2.5-flash-lite veya kota: https://ai.google.dev/gemini-api/docs/rate-limits")
				time.Sleep(60 * time.Second)
			}
			if strings.Contains(err.Error(), "400") && (strings.Contains(err.Error(), "API key") || strings.Contains(err.Error(), "API_KEY")) {
				log.Println("ℹ️  Yeni anahtar: https://aistudio.google.com/apikey — borsa.env içinde BORSA_GEMINI_API_KEY güncelleyin.")
			}
			if strings.Contains(err.Error(), "404") && strings.Contains(err.Error(), "not found") {
				log.Println("ℹ️  Model adı geçersiz: BORSA_GEMINI_MODEL=gemini-2.5-flash veya gemini-flash-latest deneyin.")
			}
			sleepGeminiCallGap()
			continue
		}
		model := cfg.Model
		if m := os.Getenv("BORSA_GEMINI_MODEL"); m != "" {
			model = m
		}
		row, err := UpsertFundamentalsFromAIJSON(sym, ins.TotalShares, price, model, raw)
		if err != nil {
			log.Printf("fundamentals DB %s: %v", sym, err)
			continue
		}
		if row != nil {
			log.Printf("✅ Bilanço güncellendi: %s (piyasa değeri ≈ %.0f)", sym, row.MarketCap)
		}
		sleepGeminiCallGap()
	}
}

// sleepGeminiCallGap semboller arası bekleme (ücretsiz katman RPM için). BORSA_GEMINI_CALL_INTERVAL, örn. 15s.
func sleepGeminiCallGap() {
	d := 12 * time.Second
	if s := strings.TrimSpace(os.Getenv("BORSA_GEMINI_CALL_INTERVAL")); s != "" {
		if x, err := time.ParseDuration(s); err == nil && x > 0 {
			d = x
		}
	}
	time.Sleep(d)
}
