package api

import (
	"encoding/json"
	"net/http"

	"borsa-oyunu/internal/database"
)

type addCompanyRequest struct {
	Symbol        string  `json:"symbol"`
	Name          string  `json:"name"`
	TotalShares   int     `json:"total_shares"`
	CurrentPrice  float64 `json:"current_price"`
}

// HandleCompanies GET: listele, POST: hisse ekle/güncelle
func HandleCompanies(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if database.DB == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "veri tabanı bağlı değil"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		list, err := database.ListCompanies()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		if list == nil {
			list = []database.Company{}
		}
		_ = json.NewEncoder(w).Encode(list)

	case http.MethodPost:
		var body addCompanyRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "geçersiz JSON"})
			return
		}
		if body.Symbol == "" || body.Name == "" || body.TotalShares <= 0 {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "symbol, name ve total_shares zorunlu"})
			return
		}
		if body.CurrentPrice <= 0 {
			body.CurrentPrice = 0.01
		}
		if err := database.UpsertCompany(body.Symbol, body.Name, body.TotalShares, body.CurrentPrice); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"ok": "kaydedildi", "symbol": body.Symbol})

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
