package api

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"borsa-oyunu/internal/database"
	"borsa-oyunu/internal/engine"
)

const testUserID = 1

type TradeMessage struct {
	Action     string  `json:"action"`
	Symbol     string  `json:"symbol"`
	Quantity   int     `json:"quantity"`
	OrderType  string  `json:"order_type"`
	LimitPrice float64 `json:"limit_price"`
}

type PriceUpdate struct {
	Type   string  `json:"type"`
	Symbol string  `json:"symbol,omitempty"`
	Price  float64 `json:"price"`
}

// USER_STATE: bağlantıda bakiye + portföy özeti
type UserState struct {
	Type         string  `json:"type"`
	Balance      float64 `json:"balance"`
	Symbol       string  `json:"symbol"`
	Shares       int     `json:"shares"`
	AveragePrice float64 `json:"average_price"`
}

// clients: her WebSocket için ayrı yazma kilidi (gorilla/websocket tek yazıcıya izin verir)
var (
	clients      = make(map[*websocket.Conn]*sync.Mutex)
	clientsMapMu sync.Mutex
)
var Broadcast = make(chan PriceUpdate)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func registerClient(ws *websocket.Conn) {
	clientsMapMu.Lock()
	clients[ws] = &sync.Mutex{}
	clientsMapMu.Unlock()
}

func unregisterClient(ws *websocket.Conn) {
	clientsMapMu.Lock()
	delete(clients, ws)
	clientsMapMu.Unlock()
}

// clientWriteJSON aynı bağlantıya eşzamanlı WriteJSON yapılmasını engeller
func clientWriteJSON(ws *websocket.Conn, v interface{}) error {
	clientsMapMu.Lock()
	mu := clients[ws]
	clientsMapMu.Unlock()
	if mu == nil {
		return ws.WriteJSON(v)
	}
	mu.Lock()
	defer mu.Unlock()
	return ws.WriteJSON(v)
}

// DB yokken (yerel test) UI ile uyumlu bellek içi cüzdan — bakiye/portföy sunucuda tutulur
type paperPosition struct {
	Shares      int
	AveragePrice float64
}

var (
	paperMu        sync.Mutex
	paperBalance   = 10000.0
	paperPositions = make(map[string]*paperPosition)
)

func paperBalanceVal() float64 {
	paperMu.Lock()
	defer paperMu.Unlock()
	return paperBalance
}

func paperSharesVal(symbol string) int {
	paperMu.Lock()
	defer paperMu.Unlock()
	pos := paperPositions[symbol]
	if pos == nil || pos.Shares <= 0 {
		return 0
	}
	return pos.Shares
}

func sendPaperUserState(ws *websocket.Conn) {
	paperMu.Lock()
	bal := paperBalance
	// snapshot of all positions
	type posEntry struct {
		symbol string
		shares int
		avg    float64
	}
	var firstSymbol string
	var firstShares int
	var firstAvg float64
	var all []posEntry
	for sym, pos := range paperPositions {
		if pos.Shares > 0 {
			if firstSymbol == "" {
				firstSymbol = sym
				firstShares = pos.Shares
				firstAvg = pos.AveragePrice
			}
			all = append(all, posEntry{symbol: sym, shares: pos.Shares, avg: pos.AveragePrice})
		}
	}
	if firstSymbol == "" {
		firstSymbol = engine.DefaultSymbol
	}
	paperMu.Unlock()
	_ = clientWriteJSON(ws, UserState{
		Type:         "USER_STATE",
		Balance:      bal,
		Symbol:       firstSymbol,
		Shares:       firstShares,
		AveragePrice: firstAvg,
	})
}

// updatePaperTrade gerçekleşen işlem tutarı (totalCost) ile cüzdanı günceller
func updatePaperTrade(sym string, action string, execQty int, totalCost float64) (float64, int, float64) {
	paperMu.Lock()
	defer paperMu.Unlock()

	if action == "AL" {
		paperBalance -= totalCost
		pos := paperPositions[sym]
		if pos == nil {
			paperPositions[sym] = &paperPosition{Shares: execQty, AveragePrice: totalCost / float64(execQty)}
		} else {
			newQ := pos.Shares + execQty
			pos.AveragePrice = (float64(pos.Shares)*pos.AveragePrice + totalCost) / float64(newQ)
			pos.Shares = newQ
		}
	} else if action == "SAT" {
		paperBalance += totalCost
		pos := paperPositions[sym]
		if pos != nil {
			pos.Shares -= execQty
			if pos.Shares <= 0 {
				delete(paperPositions, sym)
			}
		}
	}
	bal := paperBalance
	pos := paperPositions[sym]
	if pos == nil {
		return bal, 0, 0
	}
	return bal, pos.Shares, pos.AveragePrice
}

// paperPositionsSnapshot returns all non-zero positions for portfolio API.
func paperPositionsSnapshot() map[string]*paperPosition {
	paperMu.Lock()
	defer paperMu.Unlock()
	out := make(map[string]*paperPosition, len(paperPositions))
	for sym, pos := range paperPositions {
		if pos.Shares > 0 {
			out[sym] = &paperPosition{Shares: pos.Shares, AveragePrice: pos.AveragePrice}
		}
	}
	return out
}

// ---------- Paper Limit Emir ----------
type paperPendingOrder struct {
	ID         int64
	Symbol     string
	Side       string
	Quantity   int
	LimitPrice float64
	CreatedAt  time.Time
}

var (
	paperPendingMu    sync.Mutex
	paperPendingSeq   int64
	paperPendingOrders []paperPendingOrder
)

func InitPaperLimitWatcher() {
	go func() {
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for range t.C {
			paperPendingMu.Lock()
			var remaining []paperPendingOrder
			for _, ord := range paperPendingOrders {
				ob, ok := engine.Book(ord.Symbol)
				if !ok {
					remaining = append(remaining, ord)
					continue
				}
				current := ob.GetLastPrice()
				triggered := false
				if ord.Side == "AL" && current <= ord.LimitPrice {
					triggered = true
				} else if ord.Side == "SAT" && current >= ord.LimitPrice {
					triggered = true
				}
				if !triggered {
					remaining = append(remaining, ord)
					continue
				}
				// bakiye kontrolü
				var estCost float64
				if ord.Side == "AL" {
					estCost = float64(ord.Quantity) * current
					if paperBalance < estCost {
						remaining = append(remaining, ord)
						continue
					}
				} else {
					pos := paperPositions[ord.Symbol]
					if pos == nil || pos.Shares < ord.Quantity {
						remaining = append(remaining, ord)
						continue
					}
				}
				paperPendingMu.Unlock()
				totalCost, execQty := ob.ProcessMarketOrder(ord.Side, ord.Quantity)
				if execQty > 0 {
					updatePaperTrade(ord.Symbol, ord.Side, execQty, totalCost)
				}
				paperPendingMu.Lock()
			}
			paperPendingOrders = remaining
			paperPendingMu.Unlock()
		}
	}()
}

func insertPaperPendingOrder(sym, side string, qty int, limitPrice float64) int64 {
	paperPendingMu.Lock()
	defer paperPendingMu.Unlock()
	paperPendingSeq++
	id := paperPendingSeq
	paperPendingOrders = append(paperPendingOrders, paperPendingOrder{
		ID:         id,
		Symbol:     sym,
		Side:       side,
		Quantity:   qty,
		LimitPrice: limitPrice,
		CreatedAt:  time.Now(),
	})
	return id
}

// ---------- Paper Opsiyon ----------
type paperOption struct {
	ID             int64
	Symbol         string
	ContractType   string
	StrikePrice    float64
	ContractsOwned int
	AverageCost    float64
	ExpiresAt      time.Time
	OpenedAt       time.Time
}

var (
	paperOptionMu   sync.Mutex
	paperOptionSeq  int64
	paperOptions    []paperOption
)

func insertPaperOption(symbol, contractType string, strikePrice float64, contracts int, averageCost float64, expiresAt time.Time) int64 {
	paperOptionMu.Lock()
	defer paperOptionMu.Unlock()
	paperOptionSeq++
	id := paperOptionSeq
	paperOptions = append(paperOptions, paperOption{
		ID:             id,
		Symbol:         symbol,
		ContractType:   contractType,
		StrikePrice:    strikePrice,
		ContractsOwned: contracts,
		AverageCost:    averageCost,
		ExpiresAt:      expiresAt,
		OpenedAt:       time.Now().UTC(),
	})
	return id
}

func getPaperOptionByID(id int64) *paperOption {
	paperOptionMu.Lock()
	defer paperOptionMu.Unlock()
	for i := range paperOptions {
		if paperOptions[i].ID == id {
			return &paperOptions[i]
		}
	}
	return nil
}

func deletePaperOption(id int64) {
	paperOptionMu.Lock()
	defer paperOptionMu.Unlock()
	for i := range paperOptions {
		if paperOptions[i].ID == id {
			paperOptions = append(paperOptions[:i], paperOptions[i+1:]...)
			return
		}
	}
}

func updatePaperOptionQuantity(id int64, qty int) {
	paperOptionMu.Lock()
	defer paperOptionMu.Unlock()
	for i := range paperOptions {
		if paperOptions[i].ID == id {
			paperOptions[i].ContractsOwned = qty
			return
		}
	}
}

func listPaperOptionsByUser(userID int) []paperOption {
	paperOptionMu.Lock()
	defer paperOptionMu.Unlock()
	out := make([]paperOption, len(paperOptions))
	copy(out, paperOptions)
	return out
}

func resolveSymbol(msg TradeMessage) string {
	if msg.Symbol != "" {
		return engine.NormalizeSymbol(msg.Symbol)
	}
	return engine.DefaultSymbol
}

func normalizeOrderType(s string) string {
	switch s {
	case "LIMIT", "OPTION", "MARKET":
		return s
	default:
		return "MARKET"
	}
}

func sendUserState(ws *websocket.Conn, userID int, symbol string) {
	if database.DB == nil {
		return
	}
	var bal float64
	err := database.DB.QueryRow(`SELECT balance FROM users WHERE id = $1`, userID).Scan(&bal)
	if err != nil {
		log.Printf("bakiye okunamadı: %v", err)
		return
	}
	var sh int
	var avg float64
	err = database.DB.QueryRow(
		`SELECT shares, average_price FROM portfolios WHERE user_id = $1 AND symbol = $2`,
		userID, symbol,
	).Scan(&sh, &avg)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("portföy okunamadı: %v", err)
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		sh, avg = 0, 0
	}
	_ = clientWriteJSON(ws, UserState{
		Type:         "USER_STATE",
		Balance:      bal,
		Symbol:       symbol,
		Shares:       sh,
		AveragePrice: avg,
	})
}

// HandleConnections: UI'dan gelen bağlantıları yönetir
func HandleConnections(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer ws.Close()
	defer unregisterClient(ws)

	registerClient(ws)
	fmt.Println("🟢 Yeni bir ajan terminale bağlandı!")

	snap := engine.SnapshotPrices()
	_ = clientWriteJSON(ws, map[string]interface{}{
		"type":   "PRICE_SNAPSHOT",
		"prices": snap,
	})
	if database.DB != nil {
		sendUserState(ws, testUserID, engine.DefaultSymbol)
	} else {
		sendPaperUserState(ws)
	}

	for {
		var msg TradeMessage
		err := ws.ReadJSON(&msg)
		if err != nil {
			break
		}

		sym := resolveSymbol(msg)
		if msg.Quantity <= 0 {
			_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Geçersiz miktar"})
			continue
		}
		if msg.Action != "AL" && msg.Action != "SAT" {
			continue
		}
		orderType := normalizeOrderType(msg.OrderType)
		if realPx, isReal := engine.GetRealAssetPrice(sym); isReal {
			userID := testUserID
			totalCost := realPx * float64(msg.Quantity)
			if msg.Action == "AL" {
				if database.DB != nil && database.GetUserBalance(userID) < totalCost {
					_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Yetersiz bakiye"})
					continue
				}
				if database.DB == nil && paperBalanceVal() < totalCost {
					_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Yetersiz bakiye"})
					continue
				}
			} else {
				var sh int
				if database.DB != nil {
					sh = database.GetUserShares(userID, sym)
				} else {
					sh = paperSharesVal(sym)
				}
				if sh < msg.Quantity {
					_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Elinde bu kadar varlık yok"})
					continue
				}
			}

			var newBal float64
			var newShares int
			var avgPrice float64
			if database.DB != nil {
				var derr error
				newBal, newShares, avgPrice, derr = database.UpdateAfterTrade(userID, sym, msg.Action, msg.Quantity, totalCost)
				if derr != nil {
					_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": derr.Error()})
					continue
				}
			} else {
				newBal, newShares, avgPrice = updatePaperTrade(sym, msg.Action, msg.Quantity, totalCost)
			}
			_ = clientWriteJSON(ws, map[string]interface{}{
				"type":      "PORTFOLIO_UPDATE",
				"balance":   newBal,
				"symbol":    sym,
				"shares":    newShares,
				"avg_price": avgPrice,
			})
			_ = database.InsertFilledOrder(userID, sym, msg.Action, "CFD", msg.Quantity, realPx, realPx, totalCost, totalCost, 1.0, "real-market-cfd")
			continue
		}

		if _, ok := engine.InstrumentBySymbol(sym); !ok {
			_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Bilinmeyen hisse sembolü."})
			continue
		}
		ob, ok := engine.Book(sym)
		if !ok {
			_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Bu sembol için tahta hazır değil."})
			continue
		}

		userID := testUserID

		lastPrice := ob.GetLastPrice()
		if msg.Action == "AL" {
			estPrice := lastPrice
			if orderType == "LIMIT" {
				if msg.LimitPrice <= 0 {
					_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Limit fiyatı girin"})
					continue
				}
				estPrice = msg.LimitPrice
			}
			estCost := float64(msg.Quantity) * estPrice
			var ok bool
			if database.DB != nil {
				ok = database.GetUserBalance(userID) >= estCost
			} else {
				ok = paperBalanceVal() >= estCost
			}
			if !ok {
				_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Yetersiz Bakiye!"})
				continue
			}
		} else {
			var sh int
			if database.DB != nil {
				sh = database.GetUserShares(userID, sym)
			} else {
				sh = paperSharesVal(sym)
			}
			if sh < msg.Quantity {
				_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Elinde bu kadar hisse yok!"})
				continue
			}
		}

		switch orderType {
		case "LIMIT":
			if msg.LimitPrice <= 0 {
				_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Limit fiyatı girin"})
				continue
			}
			var orderID int64
			var err error
			if database.DB != nil {
				orderID, err = database.InsertPendingLimitOrder(userID, sym, msg.Action, msg.Quantity, msg.LimitPrice, lastPrice)
			} else {
				orderID = insertPaperPendingOrder(sym, msg.Action, msg.Quantity, msg.LimitPrice)
			}
			if err != nil {
				_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Limit emri kaydedilemedi"})
				continue
			}
			_ = clientWriteJSON(ws, map[string]interface{}{
				"type":        "ORDER_ACCEPTED",
				"order_id":    orderID,
				"order_type":  "LIMIT",
				"symbol":      sym,
				"side":        msg.Action,
				"quantity":    msg.Quantity,
				"limit_price": msg.LimitPrice,
				"time":        database.NowUTC(),
			})
			continue
		case "OPTION":
			if msg.LimitPrice > 0 {
				if (msg.Action == "AL" && lastPrice > msg.LimitPrice) || (msg.Action == "SAT" && lastPrice < msg.LimitPrice) {
					_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Opsiyon fiyat koşulu henüz sağlanmadı"})
					continue
				}
			}
		}

		totalCost, execQty := ob.ProcessMarketOrder(msg.Action, msg.Quantity)

		if execQty > 0 {
			execPrice := totalCost / float64(execQty)
			marginUsed := totalCost

			var newBal float64
			var newShares int
			var avgPrice float64
			if database.DB != nil {
				var derr error
				newBal, newShares, avgPrice, derr = database.UpdateAfterTrade(userID, sym, msg.Action, execQty, totalCost)
				if derr != nil {
					log.Printf("KRİTİK: emir tahtasında işlem oldu fakat DB güncellenemedi: %v", derr)
					_ = clientWriteJSON(ws, map[string]string{
						"type":    "ERROR",
						"message": "Tahta işlemi gerçekleşti; veri tabanı (portföy/bakiye) güncellenemedi. Sunucu loguna bakın: " + derr.Error(),
					})
					continue
				}
			} else {
				newBal, newShares, avgPrice = updatePaperTrade(sym, msg.Action, execQty, totalCost)
			}

			_ = database.InsertFilledOrder(
				userID, sym, msg.Action, orderType, execQty,
				lastPrice, execPrice, totalCost, marginUsed, 1.0,
				fmt.Sprintf("req_qty=%d", msg.Quantity),
			)
			_ = clientWriteJSON(ws, map[string]interface{}{
				"type":      "PORTFOLIO_UPDATE",
				"balance":   newBal,
				"symbol":    sym,
				"shares":    newShares,
				"avg_price": avgPrice,
			})
			fmt.Printf(">>> [İŞLEM BAŞARILI] %d lot %s %s (%s) yapıldı.\n", execQty, sym, msg.Action, orderType)
		} else {
			_ = clientWriteJSON(ws, map[string]string{"type": "ERROR", "message": "Piyasada eşleşecek emir bulunamadı!"})
		}
	}
}

// HandleMessages: fiyat güncellemeleri + Time & Sales bandı
func HandleMessages() {
	for {
		select {
		case msg := <-Broadcast:
			broadcastToAllClients(msg)
		case tp := <-TradePrintChan:
			broadcastToAllClients(tp)
		}
	}
}

// ListenToEngine: Engine paketinden gelen fiyat değişimlerini dinler
func ListenToEngine() {
	for tick := range engine.PriceUpdateChan {
		if database.DB != nil {
			if err := database.UpdateCompanyCurrentPrice(tick.Symbol, tick.Price); err != nil {
				log.Printf("companies.current_price güncellenemedi (%s): %v", tick.Symbol, err)
			}
			triggered, err := database.FetchTriggeredLimitOrders(tick.Symbol, tick.Price, 12)
			if err != nil {
				log.Printf("limit emir tarama: %v", err)
			} else {
				for _, ord := range triggered {
					ob, ok := engine.Book(ord.Symbol)
					if !ok {
						_ = database.MarkOrderRejected(ord.ID, "tahta yok")
						continue
					}
					if ord.Side == "AL" && database.GetUserBalance(ord.UserID) < (float64(ord.Quantity)*tick.Price) {
						_ = database.MarkOrderRejected(ord.ID, "tetikte bakiye yetersiz")
						continue
					}
					if ord.Side == "SAT" && database.GetUserShares(ord.UserID, ord.Symbol) < ord.Quantity {
						_ = database.MarkOrderRejected(ord.ID, "tetikte lot yetersiz")
						continue
					}
					totalCost, execQty := ob.ProcessMarketOrder(ord.Side, ord.Quantity)
					if execQty <= 0 {
						_ = database.MarkOrderRejected(ord.ID, "tetikte likidite yok")
						continue
					}
					if _, _, _, err := database.UpdateAfterTrade(ord.UserID, ord.Symbol, ord.Side, execQty, totalCost); err != nil {
						_ = database.MarkOrderRejected(ord.ID, "db güncelleme hatası")
						continue
					}
					execPrice := totalCost / float64(execQty)
					_ = database.MarkOrderFilled(ord.ID, execPrice, execQty, totalCost, "tetiklenerek çalıştı")
					_ = database.InsertFilledOrder(ord.UserID, ord.Symbol, ord.Side, "LIMIT", execQty, ord.LimitPrice, execPrice, totalCost, totalCost, 1.0, "pending->filled")
				}
			}
		}
		Broadcast <- PriceUpdate{
			Type:   "PRICE_UPDATE",
			Symbol: tick.Symbol,
			Price:  tick.Price,
		}
	}
}
