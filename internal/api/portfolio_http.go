package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"borsa-oyunu/internal/database"
	"borsa-oyunu/internal/engine"
)

// paperPortfolioResponse paper modda portföy döndürür.
func paperPortfolioResponse() map[string]interface{} {
	positions := paperPositionsSnapshot()
	posList := make([]map[string]interface{}, 0, len(positions))
	var totalMV float64
	for sym, pos := range positions {
		px := 0.0
		if ob, ok := engine.Book(sym); ok {
			px = ob.GetLastPrice()
		} else if ins, ok := engine.InstrumentBySymbol(sym); ok {
			px = ins.InitialPrice
		}
		mv := float64(pos.Shares) * px
		totalMV += mv
		posList = append(posList, map[string]interface{}{
			"symbol":        sym,
			"shares":        pos.Shares,
			"average_price": pos.AveragePrice,
			"current_price": px,
			"market_value":  mv,
		})
	}
	paperMu.Lock()
	bal := paperBalance
	paperMu.Unlock()
	// paper opsiyonlar
	paperOpts := listPaperOptionsByUser(1)
	optList := make([]map[string]interface{}, 0, len(paperOpts))
	var optionsMV float64
	const optionMTMSettleWindow = 3 * time.Second
	now := time.Now()
	for _, c := range paperOpts {
		curPremium := engine.CalculateSingleOptionPremium(
			c.Symbol,
			currentPriceForSymbol(c.Symbol),
			c.StrikePrice,
			c.ExpiresAt,
			c.ContractType,
		)
		curPrice := curPremium * 100.0
		costBasis := c.AverageCost * float64(c.ContractsOwned)
		mv := curPrice * float64(c.ContractsOwned)
		pl := mv - costBasis
		if !c.OpenedAt.IsZero() && now.Sub(c.OpenedAt) < optionMTMSettleWindow {
			curPrice = c.AverageCost
			mv = costBasis
			pl = 0
		}
		optionsMV += mv
		optList = append(optList, map[string]interface{}{
			"id":              c.ID,
			"symbol":          c.Symbol,
			"contract_type":   c.ContractType,
			"strike_price":    c.StrikePrice,
			"contracts_owned": c.ContractsOwned,
			"average_cost":    c.AverageCost,
			"current_price":   curPrice,
			"market_value":    mv,
			"profit_loss":     pl,
			"expiry_date":     c.ExpiresAt.UTC().Format(time.RFC3339),
		})
	}
	return map[string]interface{}{
		"user_id":              1,
		"balance":              bal,
		"positions":            posList,
		"option_positions":     optList,
		"total_market_value":   totalMV,
		"options_market_value": optionsMV,
		"total_assets":         bal + totalMV + optionsMV,
	}
}

type optionPosition struct {
	ID             int64   `json:"id"`
	Symbol         string  `json:"symbol"`
	ContractType   string  `json:"contract_type"`
	StrikePrice    float64 `json:"strike_price"`
	ContractsOwned int     `json:"contracts_owned"`
	AverageCost    float64 `json:"average_cost"`
	CurrentPrice   float64 `json:"current_price"`
	MarketValue    float64 `json:"market_value"`
	ProfitLoss     float64 `json:"profit_loss"`
	ExpiryDate     string  `json:"expiry_date"`
}

// HandlePortfolio GET ?user_id=1 — kullanıcı portföyü + nakit + toplam varlık
func HandlePortfolio(w http.ResponseWriter, r *http.Request) {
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
		_ = json.NewEncoder(w).Encode(paperPortfolioResponse())
		return
	}

	q := r.URL.Query().Get("user_id")
	if q == "" {
		q = "1"
	}
	userID, err := strconv.Atoi(q)
	if err != nil || userID < 1 {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "geçersiz user_id"})
		return
	}

	summary, err := database.GetPortfolioByUserID(userID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	contracts, err := database.ListPlayerContractsByUser(userID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	optionLines := make([]optionPosition, 0, len(contracts))
	var optionsMV float64
	const optionMTMSettleWindow = 3 * time.Second
	now := time.Now()
	for _, c := range contracts {
		curPremium := engine.CalculateSingleOptionPremium(
			c.Symbol,
			currentPriceForSymbol(c.Symbol),
			c.StrikePrice,
			c.ExpiresAt,
			c.ContractType,
		)
		curPrice := curPremium * 100.0
		costBasis := c.AverageCost * float64(c.ContractsOwned)
		mv := curPrice * float64(c.ContractsOwned)
		pl := mv - costBasis
		// Yeni açılan pozisyonda dayanak birkaç tick oynayınca anında sahte K/Z görünmesin: kısa süre maliyet = işaretleme.
		if !c.OpenedAt.IsZero() && now.Sub(c.OpenedAt) < optionMTMSettleWindow {
			curPrice = c.AverageCost
			mv = costBasis
			pl = 0
		}
		optionsMV += mv
		optionLines = append(optionLines, optionPosition{
			ID:             c.ID,
			Symbol:         c.Symbol,
			ContractType:   c.ContractType,
			StrikePrice:    c.StrikePrice,
			ContractsOwned: c.ContractsOwned,
			AverageCost:    c.AverageCost,
			CurrentPrice:   curPrice,
			MarketValue:    mv,
			ProfitLoss:     pl,
			ExpiryDate:     c.ExpiresAt.UTC().Format(time.RFC3339),
		})
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"user_id":             summary.UserID,
		"balance":             summary.Balance,
		"positions":           summary.Positions,
		"option_positions":    optionLines,
		"total_market_value":  summary.TotalMarketValue,
		"options_market_value": optionsMV,
		"total_assets":        summary.Balance + summary.TotalMarketValue + optionsMV,
	})
}
