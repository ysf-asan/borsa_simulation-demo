package engine

import (
	"fmt"
	"sort"
	"sync"

	"borsa-oyunu/internal/models"
)

// PriceTick sembol bazlı fiyat yayını (WebSocket / DB senkronu).
type PriceTick struct {
	Symbol string
	Price  float64
}

var PriceUpdateChan = make(chan PriceTick, 512)

type OrderBook struct {
	Symbol    string
	Bids      []models.Order
	Asks      []models.Order
	LastPrice float64
	mu        sync.Mutex // Tahtayı koruyacak Kilit (Trafik Polisi)
}

var (
	booksMu sync.RWMutex
	books   = make(map[string]*OrderBook)
)

// OnTradeFill her tahta eşleşmesinde (lot > 0) çağrılır; import döngüsü olmaması için database burayı main’de atar.
var OnTradeFill func(symbol string, price float64, volume int)

func emitTradeFill(symbol string, price float64, volume int) {
	if OnTradeFill != nil && volume > 0 {
		OnTradeFill(symbol, price, volume)
	}
}

// RegisterBook yeni tahta kaydeder; varsa mevcut olanı döner.
func RegisterBook(symbol string, lastPrice float64) *OrderBook {
	booksMu.Lock()
	defer booksMu.Unlock()
	if ob, ok := books[symbol]; ok {
		return ob
	}
	ob := &OrderBook{Symbol: symbol, LastPrice: lastPrice}
	books[symbol] = ob
	return ob
}

// Book kayıtlı sembol için tahta; yoksa ok=false.
func Book(symbol string) (*OrderBook, bool) {
	booksMu.RLock()
	defer booksMu.RUnlock()
	ob, ok := books[symbol]
	return ob, ok
}

// SnapshotPrices tüm tahtaların son fiyatı (WS açılış anlık görüntüsü).
func SnapshotPrices() map[string]float64 {
	booksMu.RLock()
	defer booksMu.RUnlock()
	m := make(map[string]float64, len(books))
	for s, ob := range books {
		ob.mu.Lock()
		m[s] = ob.LastPrice
		ob.mu.Unlock()
	}
	return m
}

// GetLastPrice, tahta fiyatını kilit altında okur (WS / DB kontrolleri için).
func (ob *OrderBook) GetLastPrice() float64 {
	ob.mu.Lock()
	defer ob.mu.Unlock()
	return ob.LastPrice
}

// SetLastPrice başlangıçta DB ile senkron veya test için (kilit altında)
func (ob *OrderBook) SetLastPrice(p float64) {
	ob.mu.Lock()
	defer ob.mu.Unlock()
	ob.LastPrice = p
}

// ApplyPriceImpact haber vb. için göreli fiyat sıçratır: yeni ≈ eski × (1+impact), impact ∈ [-0.5, 0.5].
func ApplyPriceImpact(symbol string, impact float64) (newPrice float64, ok bool) {
	symbol = NormalizeSymbol(symbol)
	ob, found := Book(symbol)
	if !found {
		return 0, false
	}
	if impact > 0.5 {
		impact = 0.5
	}
	if impact < -0.5 {
		impact = -0.5
	}
	ob.mu.Lock()
	p := ob.LastPrice * (1.0 + impact)
	if p < 0.01 {
		p = 0.01
	}
	ob.LastPrice = p
	ob.mu.Unlock()
	// Bloklayan gönderim: dolu kanalda default ile düşürülürse UI/DB hiç güncellenmezdi.
	PriceUpdateChan <- PriceTick{Symbol: symbol, Price: p}
	return p, true
}

// AddOrder: Hem botların hem oyuncuların emrini sıraya sokan güvenli fonksiyon
func (ob *OrderBook) AddOrder(order models.Order) {
	// 1. KAPIYI KİLİTLE (Başka kimse tahtaya müdahale edemez)
	ob.mu.Lock()

	if order.Type == models.Buy {
		ob.Bids = append(ob.Bids, order)
		sort.Slice(ob.Bids, func(i, j int) bool { return ob.Bids[i].Price > ob.Bids[j].Price })
	} else if order.Type == models.Sell {
		ob.Asks = append(ob.Asks, order)
		sort.Slice(ob.Asks, func(i, j int) bool { return ob.Asks[i].Price < ob.Asks[j].Price })
	}

	priceChanged := false

	// 2. Kilitliyken eşleştirmeleri yap (MatchOrders mantığını buraya aldık)
	for len(ob.Bids) > 0 && len(ob.Asks) > 0 {
		topBid := &ob.Bids[0]
		topAsk := &ob.Asks[0]

		if topBid.Price >= topAsk.Price {
			tradePrice := topAsk.Price
			tradeQuantity := topBid.Quantity
			if topAsk.Quantity < topBid.Quantity {
				tradeQuantity = topAsk.Quantity
			}

			topBid.Quantity -= tradeQuantity
			topAsk.Quantity -= tradeQuantity

			if ob.LastPrice != tradePrice {
				ob.LastPrice = tradePrice
				priceChanged = true
			}

			if topBid.Quantity == 0 {
				ob.Bids = ob.Bids[1:]
			}
			if topAsk.Quantity == 0 {
				ob.Asks = ob.Asks[1:]
			}

			emitTradeFill(ob.Symbol, tradePrice, tradeQuantity)
		} else {
			break
		}
	}

	// Son fiyatı hafızaya al
	currentPrice := ob.LastPrice

	// 3. İŞLEM BİTTİ, KİLİDİ AÇ (Sıradaki emir girebilir)
	ob.mu.Unlock()

	// 4. Eğer fiyat değiştiyse, kilidi açtıktan sonra UI'a haber ver
	if priceChanged {
		fmt.Printf(">>> [TAHTA] %s Yeni Fiyat: %.2f\n", ob.Symbol, currentPrice)
		PriceUpdateChan <- PriceTick{Symbol: ob.Symbol, Price: currentPrice}
	}
}

// ProcessMarketOrder: Sadece mevcut likiditeyi tüketen gerçekçi Piyasa Emri
func (ob *OrderBook) ProcessMarketOrder(action string, quantity int) (float64, int) {
	ob.mu.Lock()

	var totalCost float64
	var executedQty int
	priceChanged := false
	remaining := quantity

	// Kısmi dolum yok: karşı tarafta istenen lot kadar toplam likidite yoksa emir hiç işlenmez.
	available := 0
	if action == "AL" {
		for i := 0; i < len(ob.Asks); i++ {
			available += ob.Asks[i].Quantity
			if available >= quantity {
				break
			}
		}
	} else if action == "SAT" {
		for i := 0; i < len(ob.Bids); i++ {
			available += ob.Bids[i].Quantity
			if available >= quantity {
				break
			}
		}
	}
	if available < quantity {
		ob.mu.Unlock()
		return 0, 0
	}

	if action == "AL" {
		for remaining > 0 && len(ob.Asks) > 0 {
			topAsk := &ob.Asks[0]
			tradeQty := remaining
			if topAsk.Quantity < remaining {
				tradeQty = topAsk.Quantity
			}

			tradePrice := topAsk.Price
			totalCost += tradePrice * float64(tradeQty)
			executedQty += tradeQty
			remaining -= tradeQty
			topAsk.Quantity -= tradeQty

			if ob.LastPrice != tradePrice {
				ob.LastPrice = tradePrice
				priceChanged = true
			}

			if topAsk.Quantity == 0 {
				ob.Asks = ob.Asks[1:]
			}

			emitTradeFill(ob.Symbol, tradePrice, tradeQty)
		}
	} else if action == "SAT" {
		for remaining > 0 && len(ob.Bids) > 0 {
			topBid := &ob.Bids[0]
			tradeQty := remaining
			if topBid.Quantity < remaining {
				tradeQty = topBid.Quantity
			}

			tradePrice := topBid.Price
			totalCost += tradePrice * float64(tradeQty)
			executedQty += tradeQty
			remaining -= tradeQty
			topBid.Quantity -= tradeQty

			if ob.LastPrice != tradePrice {
				ob.LastPrice = tradePrice
				priceChanged = true
			}

			if topBid.Quantity == 0 {
				ob.Bids = ob.Bids[1:]
			}

			emitTradeFill(ob.Symbol, tradePrice, tradeQty)
		}
	}

	last := ob.LastPrice
	ob.mu.Unlock()

	if priceChanged {
		fmt.Printf(">>> [TAHTA] %s Yeni Fiyat: %.2f\n", ob.Symbol, last)
		PriceUpdateChan <- PriceTick{Symbol: ob.Symbol, Price: last}
	}

	return totalCost, executedQty
}

// BookLevel tek kademe (API / derinlik paneli).
type BookLevel struct {
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
}

// DepthSnapshot en fazla maxLevels alış/satış kademesi ve son fiyat (kilit altında kopya).
func DepthSnapshot(symbol string, maxLevels int) (last float64, bids, asks []BookLevel, ok bool) {
	if maxLevels < 1 {
		maxLevels = 12
	}
	ob, found := Book(symbol)
	if !found {
		return 0, nil, nil, false
	}
	ob.mu.Lock()
	defer ob.mu.Unlock()
	last = ob.LastPrice
	for i := 0; i < len(ob.Bids) && i < maxLevels; i++ {
		o := ob.Bids[i]
		bids = append(bids, BookLevel{Price: o.Price, Quantity: o.Quantity})
	}
	for i := 0; i < len(ob.Asks) && i < maxLevels; i++ {
		o := ob.Asks[i]
		asks = append(asks, BookLevel{Price: o.Price, Quantity: o.Quantity})
	}
	return last, bids, asks, true
}
