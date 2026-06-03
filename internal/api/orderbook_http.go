package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"borsa-oyunu/internal/engine"
)

// HandleOrderBook GET ?symbol=ANAAIR&levels=12 — tahta alış/satış kademeleri + hacim oranı.
func HandleOrderBook(w http.ResponseWriter, r *http.Request) {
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
	symbol := engine.NormalizeSymbol(r.URL.Query().Get("symbol"))
	if symbol == "" {
		symbol = engine.DefaultSymbol
	}
	levels := 12
	if s := strings.TrimSpace(r.URL.Query().Get("levels")); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v > 0 && v <= 50 {
			levels = v
		}
	}
	last, bids, asks, ok := engine.DepthSnapshot(symbol, levels)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "tahta yok"})
		return
	}
	var bidVol, askVol int
	for _, b := range bids {
		bidVol += b.Quantity
	}
	for _, a := range asks {
		askVol += a.Quantity
	}
	total := bidVol + askVol
	var bidPct float64
	if total > 0 {
		bidPct = (float64(bidVol) / float64(total)) * 100.0
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"symbol":         symbol,
		"last_price":     last,
		"bids":           bids,
		"asks":           asks,
		"total_bid_qty":  bidVol,
		"total_ask_qty":  askVol,
		"bid_volume_pct": bidPct,
		"ask_volume_pct": 100.0 - bidPct,
	})
}
