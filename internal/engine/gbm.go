package engine

import (
	"math"
	"math/rand"
	"time"
)

// InitRand, rastgele sayı üreticisine tohum verir
func InitRand() {
	rand.Seed(time.Now().UnixNano())
}

// CalculateNextPrice, GBM formülü ile hissenin bir sonraki fiyatını hesaplar
func CalculateNextPrice(currentPrice float64, drift float64, volatility float64, dt float64) float64 {
	// Standart normal dağılımlı rastgele sayı (Z)
	z := rand.NormFloat64()

	// GBM Formülü: S * exp((drift - (volatilite^2)/2)*dt + volatilite * sqrt(dt) * Z)
	power := (drift-(math.Pow(volatility, 2)/2))*dt + volatility*math.Sqrt(dt)*z

	nextPrice := currentPrice * math.Exp(power)

	// Fiyatın küsuratını 2 haneye yuvarlama
	return math.Round(nextPrice*100) / 100
}
