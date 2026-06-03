package engine

import (
	"math"
	"testing"
)

func TestCalculateNextPricePositive(t *testing.T) {
	InitRand()
	price := 100.0
	next := CalculateNextPrice(price, 0.0, 0.02, 1.0/365.0)
	if next <= 0 {
		t.Fatalf("expected positive price, got %f", next)
	}
}

func TestCalculateNextPriceNoDrift(t *testing.T) {
	InitRand()
	price := 100.0
	sum := 0.0
	n := 1000
	for i := 0; i < n; i++ {
		sum += CalculateNextPrice(price, 0.0, 0.001, 1.0/365.0)
	}
	avg := sum / float64(n)
	// With very low vol, average should stay near initial price
	diff := math.Abs(avg - price)
	if diff > 2.0 {
		t.Fatalf("expected avg near %.2f, got %.2f (diff=%.2f)", price, avg, diff)
	}
}

func TestCalculateNextPriceVolatility(t *testing.T) {
	InitRand()
	price := 100.0
	highVol := 0.5
	lowVol := 0.001
	n := 500
	highSum := 0.0
	lowSum := 0.0
	for i := 0; i < n; i++ {
		highSum += math.Abs(CalculateNextPrice(price, 0.0, highVol, 1.0/365.0) - price)
		lowSum += math.Abs(CalculateNextPrice(price, 0.0, lowVol, 1.0/365.0) - price)
	}
	highAvg := highSum / float64(n)
	lowAvg := lowSum / float64(n)
	if highAvg <= lowAvg {
		t.Fatalf("expected high vol (%.4f) to produce larger moves than low vol (%.4f)", highAvg, lowAvg)
	}
}

func TestCalculateNextPriceRounding(t *testing.T) {
	InitRand()
	price := 100.0
	for i := 0; i < 100; i++ {
		next := CalculateNextPrice(price, 0.0, 0.1, 1.0/365.0)
		rounded := math.Round(next*100) / 100
		if math.Abs(next-rounded) > 0.001 {
			t.Fatalf("expected rounded to 2 decimals, got %f", next)
		}
	}
}
