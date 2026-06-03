package api

import (
	"encoding/json"
	"log"
	"net/http"

	"borsa-oyunu/internal/database"
	"borsa-oyunu/internal/engine"
)

// instrumentAPI motor alanları + günlük % için DB referans fiyatı.
type instrumentAPI struct {
	Symbol          string  `json:"symbol"`
	Name            string  `json:"name"`
	TotalShares     int     `json:"total_shares"`
	InitialPrice    float64 `json:"initial_price"`
	Volatility      float64 `json:"volatility"`
	VolatilityClass string  `json:"volatility_class"`
	VolatilityNote  string  `json:"volatility_note"`
	PctRefPrice     float64 `json:"pct_ref_price"`
	DbCurrentPrice  float64 `json:"db_current_price"`
}

// HandleInstruments GET: katalog + varsa DB’den son fiyat ve gün referansı (yenilemede Gün % korunur).
func HandleInstruments(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	refs, err := database.CompanyPriceRefs()
	if err != nil {
		log.Printf("instruments: CompanyPriceRefs: %v", err)
		refs = nil
	}

	list := engine.AllInstruments()
	out := make([]instrumentAPI, 0, len(list))
	for _, ins := range list {
		row := instrumentAPI{
			Symbol:          ins.Symbol,
			Name:            ins.Name,
			TotalShares:     ins.TotalShares,
			InitialPrice:    ins.InitialPrice,
			Volatility:      ins.Volatility,
			VolatilityClass: ins.VolatilityClass,
			VolatilityNote:  ins.VolatilityNote,
			PctRefPrice:     ins.InitialPrice,
			DbCurrentPrice:  ins.InitialPrice,
		}
		if refs != nil {
			if pr, ok := refs[ins.Symbol]; ok {
				row.DbCurrentPrice = pr.Current
				if pr.Ref > 0 {
					row.PctRefPrice = pr.Ref
				}
			}
		}
		out = append(out, row)
	}
	_ = json.NewEncoder(w).Encode(out)
}
