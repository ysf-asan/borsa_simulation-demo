package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"borsa-oyunu/internal/database"
	"borsa-oyunu/internal/engine"
)

const maxChartDrawingsBody = 512 * 1024

// HandleChartDrawings GET/PUT ?user_id=&symbol= — KlineCharts çizimleri (sembol başına).
func HandleChartDrawings(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	q := r.URL.Query()
	userQ := q.Get("user_id")
	if userQ == "" {
		userQ = "1"
	}
	userID, err := strconv.Atoi(userQ)
	if err != nil || userID < 1 {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "geçersiz user_id"})
		return
	}
	symbol := engine.NormalizeSymbol(q.Get("symbol"))
	if symbol == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "symbol gerekli"})
		return
	}
	if _, ok := engine.InstrumentBySymbol(symbol); !ok {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "bilinmeyen sembol"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		if database.DB == nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"overlays": []any{}, "offline": true})
			return
		}
		raw, err := database.GetChartDrawings(userID, symbol)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		var arr []any
		if err := json.Unmarshal(raw, &arr); err != nil {
			arr = []any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"overlays": arr, "offline": false})

	case http.MethodPut:
		body, err := io.ReadAll(io.LimitReader(r.Body, maxChartDrawingsBody+1))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(body) > maxChartDrawingsBody {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "çok büyük gövde"})
			return
		}
		var req struct {
			Overlays []json.RawMessage `json:"overlays"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "geçersiz JSON"})
			return
		}
		if req.Overlays == nil {
			req.Overlays = []json.RawMessage{}
		}
		if len(req.Overlays) > 200 {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "en fazla 200 çizim"})
			return
		}
		for _, o := range req.Overlays {
			var m map[string]any
			if json.Unmarshal(o, &m) != nil {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "geçersiz overlay öğesi"})
				return
			}
			n, _ := m["name"].(string)
			if strings.TrimSpace(n) == "" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "overlay.name gerekli"})
				return
			}
		}
		payload, err := json.Marshal(req.Overlays)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if database.DB == nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "offline": true})
			return
		}
		if err := database.UpsertChartDrawings(userID, symbol, payload); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "offline": false})

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
