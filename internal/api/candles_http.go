package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"borsa-oyunu/internal/database"
)

// HandleCandles GET ?symbol=ANAAIR&limit=50 — 1 dakikalık OHLCV (TimescaleDB: time_bucket; yoksa date_trunc).
func HandleCandles(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if database.DB == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "veri tabanı bağlı değil"})
		return
	}

	symbol := r.URL.Query().Get("symbol")
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}

	bars, err := database.GetCandles1Minute(symbol, limit)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if bars == nil {
		bars = []database.CandleBar{}
	}
	_ = json.NewEncoder(w).Encode(bars)
}
