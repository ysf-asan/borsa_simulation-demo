package database

import (
	"log"
	"sync"
	"sync/atomic"
	"time"
)

type tradeTickRow struct {
	symbol string
	price  float64
	volume int
}

const tradeTickQueueSize = 8192

var (
	tradeTickCh         = make(chan tradeTickRow, tradeTickQueueSize)
	tickWriterOnce      sync.Once
	tradeTickDropWarnTs int64
)

// StartTradeTickWriter tek seferlik arka plan INSERT worker’ı başlatır (RDS’e yığılma yapmamak için kanal).
func StartTradeTickWriter() {
	tickWriterOnce.Do(func() {
		for i := 0; i < 4; i++ {
			go tradeTickWriterLoop()
		}
	})
}

func tradeTickWriterLoop() {
	for row := range tradeTickCh {
		if DB == nil {
			continue
		}
		_, err := DB.Exec(`
			INSERT INTO trades_tick (symbol, price, volume)
			VALUES ($1, $2, $3)`,
			row.symbol, row.price, row.volume)
		if err != nil {
			log.Printf("trades_tick INSERT: %v", err)
		}
	}
}

// EnqueueTradeTick eşleşen işlem hacmini asenkron yazar; engine import döngüsü olmadan callback ile çağrılır.
func EnqueueTradeTick(symbol string, price float64, volume int) {
	if DB == nil || volume <= 0 {
		return
	}
	select {
	case tradeTickCh <- tradeTickRow{symbol: symbol, price: price, volume: volume}:
	default:
		now := time.Now().Unix()
		prev := atomic.LoadInt64(&tradeTickDropWarnTs)
		if now-prev >= 5 && atomic.CompareAndSwapInt64(&tradeTickDropWarnTs, prev, now) {
			log.Printf("⚠️ trades_tick kuyruğu dolu, tick atlandı: %s (buffer=%d)", symbol, tradeTickQueueSize)
		}
	}
}
