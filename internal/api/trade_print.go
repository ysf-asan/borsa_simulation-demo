package api

import (
	"log"
	"time"

	"github.com/gorilla/websocket"
)

// TradePrintChan gerçekleşen eşleşmeleri tüm WS istemcilerine yayınlar (Time & Sales).
var TradePrintChan = make(chan TradePrintMsg, 512)

// TradePrintMsg ham işlem bandı satırı.
type TradePrintMsg struct {
	Type   string  `json:"type"`
	Symbol string  `json:"symbol"`
	Price  float64 `json:"price"`
	Volume int     `json:"volume"`
	Time   string  `json:"time"`
}

func broadcastToAllClients(v interface{}) {
	clientsMapMu.Lock()
	snapshot := make([]*websocket.Conn, 0, len(clients))
	for c := range clients {
		snapshot = append(snapshot, c)
	}
	clientsMapMu.Unlock()
	for _, c := range snapshot {
		if err := clientWriteJSON(c, v); err != nil {
			log.Printf("broadcast: %v", err)
			_ = c.Close()
			unregisterClient(c)
		}
	}
}

// BroadcastTradePrint tahta eşleşmesi — DB yazımından bağımsız UI bandı.
func BroadcastTradePrint(symbol string, price float64, volume int) {
	if volume <= 0 {
		return
	}
	msg := TradePrintMsg{
		Type:   "TRADE_PRINT",
		Symbol: symbol,
		Price:  price,
		Volume: volume,
		Time:   time.Now().UTC().Format(time.RFC3339Nano),
	}
	select {
	case TradePrintChan <- msg:
	default:
		log.Printf("TradePrintChan dolu, düşürüldü: %s", symbol)
	}
}
