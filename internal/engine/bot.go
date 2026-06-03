package engine

import (
	"fmt"
	"math/rand"
	"strconv"
	"time"

	"borsa-oyunu/internal/models"
)

// StartMarketMaker her hisse için ayrı goroutine: uzun süreli piyasa döngüsü (trend hafızası) + sembol volatilitesi ve driftSkew.
func StartMarketMaker(ob *OrderBook, volatility float64, driftSkew float64) {
	fmt.Printf("🤖 Akıllı piyasa yapıcı: %s (σ≈%.4f, trend hafızalı)\n", ob.Symbol, volatility)
	botIDCounter := 1

	currentDrift := 0.0
	ticksRemainingInTrend := 0
	currentTrendName := "Yatay"

	for {
		time.Sleep(2 * time.Second)

		if ticksRemainingInTrend <= 0 {
			trendType := rand.Intn(100)

			if trendType > 85 {
				currentDrift = 0.15 + (rand.Float64() * 0.1)
				currentTrendName = "Güçlü Boğa 🐂"
			} else if trendType < 15 {
				currentDrift = -0.15 - (rand.Float64() * 0.1)
				currentTrendName = "Güçlü Ayı 🐻"
			} else if trendType >= 15 && trendType <= 50 {
				currentDrift = 0.05
				currentTrendName = "Hafif Pozitif ↗️"
			} else {
				currentDrift = -0.05
				currentTrendName = "Hafif Negatif ↘️"
			}

			ticksRemainingInTrend = rand.Intn(400) + 100
			fmt.Printf("🌊 [%s] PİYASA DÖNGÜSÜ → %s | Süre: %d işlem (~%d sn)\n",
				ob.Symbol, currentTrendName, ticksRemainingInTrend, ticksRemainingInTrend*2)
		}

		ticksRemainingInTrend--

		effectiveDrift := currentDrift + driftSkew
		fairValue := CalculateNextPrice(ob.GetLastPrice(), effectiveDrift, volatility, 1.0/365.0)

		askPrice := fairValue * (1.0 + (rand.Float64() * 0.005))
		askOrder := models.Order{
			ID:       "Bot_Sat_" + strconv.Itoa(botIDCounter),
			Type:     models.Sell,
			Price:    askPrice,
			Quantity: rand.Intn(50) + 10,
		}

		bidPrice := fairValue * (1.0 - (rand.Float64() * 0.005))
		bidOrder := models.Order{
			ID:       "Bot_Al_" + strconv.Itoa(botIDCounter),
			Type:     models.Buy,
			Price:    bidPrice,
			Quantity: rand.Intn(50) + 10,
		}

		ob.AddOrder(askOrder)
		ob.AddOrder(bidOrder)

		botIDCounter++
	}
}
