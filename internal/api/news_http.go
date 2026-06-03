package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"borsa-oyunu/internal/database"
)

// HandleNewsRecent GET /api/news/recent?limit=20 — son yayınlanan haberler (DB).
func HandleNewsRecent(w http.ResponseWriter, r *http.Request) {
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
	limit := 25
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	list, err := database.ListRecentNewsBroadcasts(limit)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if list == nil {
		list = []database.NewsFlashPayload{}
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"type":  "NEWS_HISTORY",
		"items": list,
	})
}
