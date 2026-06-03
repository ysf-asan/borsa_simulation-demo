package database

import (
	"encoding/json"
	"log"
	"time"
)

func ensureCompanyFundamentalsHistoryTable() {
	if DB == nil {
		return
	}
	_, err := DB.Exec(`
CREATE TABLE IF NOT EXISTS company_fundamentals_history (
	id BIGSERIAL PRIMARY KEY,
	symbol VARCHAR(10) NOT NULL,
	recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	snapshot JSONB NOT NULL,
	source_model VARCHAR(80) NOT NULL DEFAULT ''
)`)
	if err != nil {
		log.Fatal("❌ company_fundamentals_history: ", err)
	}
	_, err = DB.Exec(`CREATE INDEX IF NOT EXISTS cf_hist_symbol_time ON company_fundamentals_history (symbol, recorded_at DESC)`)
	if err != nil {
		log.Fatal("❌ cf_hist indeks: ", err)
	}
}

// LogFundamentalsSnapshot bilanço güncellemesini geçmişe yazar (AI ham çıktı + normalize satır).
func LogFundamentalsSnapshot(symbol string, sourceModel string, aiRaw []byte, row *CompanyFundamentals) {
	if DB == nil || row == nil {
		return
	}
	snap := map[string]interface{}{
		"fundamentals": row,
		"ai_raw":       json.RawMessage(aiRaw),
		"recorded_at":  time.Now().UTC().Format(time.RFC3339Nano),
	}
	b, err := json.Marshal(snap)
	if err != nil {
		log.Printf("fundamentals history marshal %s: %v", symbol, err)
		return
	}
	_, err = DB.Exec(
		`INSERT INTO company_fundamentals_history (symbol, snapshot, source_model) VALUES ($1, $2, $3)`,
		symbol, b, sourceModel,
	)
	if err != nil {
		log.Printf("fundamentals history insert %s: %v", symbol, err)
	}
}
