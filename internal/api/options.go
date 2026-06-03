package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"borsa-oyunu/internal/database"
	"borsa-oyunu/internal/engine"
)

type buyOptionReq struct {
	UserID       int     `json:"user_id"`
	Symbol       string  `json:"symbol"`
	ContractType string  `json:"contract_type"` // CALL/PUT
	StrikePrice  float64 `json:"strike_price"`
	Contracts    int     `json:"contracts"`
	DaysToExpiry int     `json:"days_to_expiry"`
}

type sellOptionReq struct {
	UserID     int   `json:"user_id"`
	ContractID int64 `json:"contract_id"`
	Contracts  int   `json:"contracts"`
}

func HandleOptionsChain(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	symbol := engine.NormalizeSymbol(r.URL.Query().Get("symbol"))
	if symbol == "" {
		symbol = engine.DefaultSymbol
	}
	days := 30
	if s := strings.TrimSpace(r.URL.Query().Get("days")); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			days = v
		}
	}
	current := currentPriceForSymbol(symbol)
	sigma := engine.OptionImpliedAnnualVol(symbol)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"symbol":             symbol,
		"current_price":      current,
		"days":               days,
		"model":              "black_scholes_european",
		"risk_free_rate":     engine.OptionsRiskFreeRate,
		"annual_volatility":  sigma,
		"exercise":           "expiry_only",
		"chain":              engine.GenerateOptionChain(symbol, current, days),
	})
}

func HandleOptionsBuy(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req buyOptionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"geçersiz json"}`, http.StatusBadRequest)
		return
	}
	if req.UserID < 1 {
		req.UserID = testUserID
	}
	req.Symbol = engine.NormalizeSymbol(req.Symbol)
	if req.Symbol == "" || req.Contracts < 1 || req.StrikePrice <= 0 {
		http.Error(w, `{"error":"eksik parametre"}`, http.StatusBadRequest)
		return
	}
	req.ContractType = strings.ToUpper(strings.TrimSpace(req.ContractType))
	if req.ContractType != "CALL" && req.ContractType != "PUT" {
		http.Error(w, `{"error":"contract_type CALL/PUT olmalı"}`, http.StatusBadRequest)
		return
	}
	if req.DaysToExpiry < 1 {
		req.DaysToExpiry = 30
	}
	expiry := time.Now().AddDate(0, 0, req.DaysToExpiry)
	premium := engine.CalculateSingleOptionPremium(req.Symbol, currentPriceForSymbol(req.Symbol), req.StrikePrice, expiry, req.ContractType)
	askPrice := premium * 100.0
	totalCost := askPrice * float64(req.Contracts)
	if database.DB != nil {
		if database.GetUserBalance(req.UserID) < totalCost {
			http.Error(w, `{"error":"yetersiz bakiye"}`, http.StatusBadRequest)
			return
		}
		if _, err := database.AdjustUserBalance(req.UserID, -totalCost); err != nil {
			http.Error(w, `{"error":"bakiye güncellenemedi"}`, http.StatusInternalServerError)
			return
		}
		err := database.InsertPlayerContract(database.PlayerContract{
			UserID:         req.UserID,
			Symbol:         req.Symbol,
			ContractType:   req.ContractType,
			StrikePrice:    req.StrikePrice,
			ContractsOwned: req.Contracts,
			AverageCost:    askPrice,
			ExpiresAt:      expiry,
			OpenedAt:       time.Now().UTC(),
		})
		if err != nil {
			_, _ = database.AdjustUserBalance(req.UserID, totalCost)
			http.Error(w, `{"error":"kontrat kaydedilemedi"}`, http.StatusInternalServerError)
			return
		}
	} else {
		// Paper mod
		paperMu.Lock()
		if paperBalance < totalCost {
			paperMu.Unlock()
			http.Error(w, `{"error":"yetersiz bakiye"}`, http.StatusBadRequest)
			return
		}
		paperBalance -= totalCost
		paperMu.Unlock()
		insertPaperOption(req.Symbol, req.ContractType, req.StrikePrice, req.Contracts, askPrice, expiry)
	}
	finalBalance := database.GetUserBalance(req.UserID)
	if database.DB == nil {
		paperMu.Lock()
		finalBalance = paperBalance
		paperMu.Unlock()
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":          true,
		"premium":     premium,
		"ask_price":   askPrice,
		"total_cost":  totalCost,
		"expires_at":  expiry.UTC().Format(time.RFC3339),
		"user_balance": finalBalance,
	})
}

// SellOptionContract oyuncunun opsiyon kağıdını vade öncesi anlık primden satar.
func SellOptionContract(userID int, contractID int64, contracts int) (float64, error) {
	contract, err := database.GetPlayerContractByID(contractID)
	if err != nil {
		return 0, err
	}
	if contract.UserID != userID {
		return 0, sql.ErrNoRows
	}
	if contracts < 1 {
		contracts = contract.ContractsOwned
	}
	if contracts > contract.ContractsOwned {
		return 0, sql.ErrNoRows
	}
	currentPremium := engine.CalculateSingleOptionPremium(
		contract.Symbol,
		currentPriceForSymbol(contract.Symbol),
		contract.StrikePrice,
		contract.ExpiresAt,
		contract.ContractType,
	)
	totalRevenue := currentPremium * 100.0 * float64(contracts)
	if _, err := database.AdjustUserBalance(userID, totalRevenue); err != nil {
		return 0, err
	}
	remaining := contract.ContractsOwned - contracts
	if remaining == 0 {
		return totalRevenue, database.DeletePlayerContract(contract.ID)
	}
	if err := database.UpdatePlayerContractQuantity(contract.ID, remaining); err != nil {
		return 0, err
	}
	return totalRevenue, nil
}

func paperSellOption(userID int, contractID int64, contracts int) (float64, error) {
	contract := getPaperOptionByID(contractID)
	if contract == nil {
		return 0, sql.ErrNoRows
	}
	if contracts < 1 {
		contracts = contract.ContractsOwned
	}
	if contracts > contract.ContractsOwned {
		return 0, sql.ErrNoRows
	}
	currentPremium := engine.CalculateSingleOptionPremium(
		contract.Symbol,
		currentPriceForSymbol(contract.Symbol),
		contract.StrikePrice,
		contract.ExpiresAt,
		contract.ContractType,
	)
	totalRevenue := currentPremium * 100.0 * float64(contracts)
	remaining := contract.ContractsOwned - contracts
	if remaining == 0 {
		deletePaperOption(contract.ID)
	} else {
		updatePaperOptionQuantity(contract.ID, remaining)
	}
	paperMu.Lock()
	paperBalance += totalRevenue
	paperMu.Unlock()
	return totalRevenue, nil
}

func HandleOptionsSell(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req sellOptionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"geçersiz json"}`, http.StatusBadRequest)
		return
	}
	if req.UserID < 1 {
		req.UserID = testUserID
	}
	if req.ContractID < 1 {
		http.Error(w, `{"error":"contract_id gerekli"}`, http.StatusBadRequest)
		return
	}
	var revenue float64
	var err error
	if database.DB != nil {
		revenue, err = SellOptionContract(req.UserID, req.ContractID, req.Contracts)
	} else {
		revenue, err = paperSellOption(req.UserID, req.ContractID, req.Contracts)
	}
	if err != nil {
		http.Error(w, `{"error":"satış başarısız"}`, http.StatusBadRequest)
		return
	}
	finalBalance := database.GetUserBalance(req.UserID)
	if database.DB == nil {
		paperMu.Lock()
		finalBalance = paperBalance
		paperMu.Unlock()
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":           true,
		"revenue":      revenue,
		"user_balance": finalBalance,
	})
}

func currentPriceForSymbol(symbol string) float64 {
	if ob, ok := engine.Book(symbol); ok {
		return ob.GetLastPrice()
	}
	if ins, ok := engine.InstrumentBySymbol(symbol); ok {
		return ins.InitialPrice
	}
	return 100
}
