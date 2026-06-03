package api

import (
	"encoding/json"
	"net/http"

	"borsa-oyunu/internal/engine"
)

// HandleRealAssets GET /api/real-assets gerçek varlık fiyatlarını döner.
func HandleRealAssets(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"items": engine.GetRealAssetsSnapshot(),
	})
}
