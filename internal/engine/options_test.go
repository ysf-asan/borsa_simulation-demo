package engine

import (
	"math"
	"testing"
	"time"
)

func TestBlackScholesCallPrice(t *testing.T) {
	// At-the-money call: S=K=100, T=1y, r=5%, σ=20%
	// Rough expected value: somewhere around 10-12
	price := blackScholesPrice(100, 100, 1.0, 0.05, 0.2, true)
	if price <= 0 {
		t.Fatalf("expected positive call price, got %f", price)
	}
	if price > 20 {
		t.Fatalf("expected call price < 20, got %f", price)
	}
}

func TestBlackScholesPutPrice(t *testing.T) {
	price := blackScholesPrice(100, 100, 1.0, 0.05, 0.2, false)
	if price <= 0 {
		t.Fatalf("expected positive put price, got %f", price)
	}
}

func TestBlackScholesPutCallParity(t *testing.T) {
	S, K, T, r, sigma := 100.0, 100.0, 1.0, 0.05, 0.2
	call := blackScholesPrice(S, K, T, r, sigma, true)
	put := blackScholesPrice(S, K, T, r, sigma, false)
	// Put-Call Parity: C - P = S - K*e^(-rT)
	lhs := call - put
	rhs := S - K*math.Exp(-r*T)
	diff := math.Abs(lhs - rhs)
	if diff > 0.01 {
		t.Fatalf("put-call parity violation: C-P=%.4f, S-Ke^(-rT)=%.4f, diff=%.4f", lhs, rhs, diff)
	}
}

func TestBlackScholesDeepInTheMoney(t *testing.T) {
	// Deep ITM call should be approximately S - K*e^(-rT)
	S, K, T, r, sigma := 200.0, 100.0, 0.5, 0.05, 0.2
	call := blackScholesPrice(S, K, T, r, sigma, true)
	lower := S - K*math.Exp(-r*T)
	if call < lower*0.95 {
		t.Fatalf("deep ITM call should be near intrinsic value: got %.2f, expected ~%.2f", call, lower)
	}
}

func TestBlackScholesDeepOutOfTheMoney(t *testing.T) {
	S, K, T, r, sigma := 100.0, 200.0, 0.5, 0.05, 0.2
	call := blackScholesPrice(S, K, T, r, sigma, true)
	if call > 1.0 {
		t.Fatalf("deep OTM call should be near zero, got %f", call)
	}
	put := blackScholesPrice(S, K, T, r, sigma, false)
	if put <= 0 {
		t.Fatalf("deep ITM put should be positive, got %f", put)
	}
}

func TestBlackScholesZeroTimeToExpiry(t *testing.T) {
	S, K := 105.0, 100.0
	call := blackScholesPrice(S, K, 0, 0.05, 0.2, true)
	if call != 5.0 {
		t.Fatalf("expired ITM call: expected 5.0, got %f", call)
	}
	put := blackScholesPrice(S, K, 0, 0.05, 0.2, false)
	if put != 0.0 {
		t.Fatalf("expired OTM put: expected 0.0, got %f", put)
	}
}

func TestBlackScholesGreeksDeltaCall(t *testing.T) {
	delta, _, _, _, _ := blackScholesGreeks(100, 100, 1.0, 0.05, 0.2, true)
	if delta <= 0 || delta >= 1 {
		t.Fatalf("ATM call delta should be between 0 and 1, got %f", delta)
	}
}

func TestBlackScholesGreeksDeltaPut(t *testing.T) {
	delta, _, _, _, _ := blackScholesGreeks(100, 100, 1.0, 0.05, 0.2, false)
	if delta >= 0 || delta < -1 {
		t.Fatalf("ATM put delta should be between -1 and 0, got %f", delta)
	}
}

func TestBlackScholesGreeksGamma(t *testing.T) {
	_, gamma, _, _, _ := blackScholesGreeks(100, 100, 1.0, 0.05, 0.2, true)
	if gamma <= 0 {
		t.Fatalf("gamma should be positive, got %f", gamma)
	}
}

func TestBlackScholesGreeksVega(t *testing.T) {
	_, _, vega, _, _ := blackScholesGreeks(100, 100, 1.0, 0.05, 0.2, true)
	if vega <= 0 {
		t.Fatalf("vega should be positive, got %f", vega)
	}
}

func TestOptionImpliedAnnualVol(t *testing.T) {
	// Default vol for unknown symbol
	vol := OptionImpliedAnnualVol("UNKNOWN")
	if vol != 0.35 {
		t.Fatalf("expected 0.35 for unknown symbol, got %f", vol)
	}
	// Known symbol
	vol = OptionImpliedAnnualVol("ANAAIR")
	if vol <= 0 {
		t.Fatalf("expected positive vol for ANAAIR, got %f", vol)
	}
}

func TestGenerateOptionChain(t *testing.T) {
	chain := GenerateOptionChain("ANAAIR", 300, 30)
	if len(chain) == 0 {
		t.Fatal("expected non-empty option chain")
	}
	// Should have both CALLs and PUTs
	hasCall := false
	hasPut := false
	for _, c := range chain {
		if c.Type == "CALL" {
			hasCall = true
		}
		if c.Type == "PUT" {
			hasPut = true
		}
	}
	if !hasCall || !hasPut {
		t.Fatal("expected both CALL and PUT options in chain")
	}
}

func TestCalculateSingleOptionPremium(t *testing.T) {
	expiry := time.Now().AddDate(0, 0, 30)
	premium := CalculateSingleOptionPremium("ANAAIR", 300, 300, expiry, "CALL")
	if premium <= 0 {
		t.Fatalf("expected positive premium, got %f", premium)
	}
}

func TestStrikeGridFromSpot(t *testing.T) {
	strikes := strikeGridFromSpot(300)
	if len(strikes) < 10 {
		t.Fatalf("expected at least 10 strikes, got %d", len(strikes))
	}
	// Should span roughly 75%-125% of spot
	minS := strikes[0]
	maxS := strikes[len(strikes)-1]
	if minS > 250 {
		t.Fatalf("expected min strike <= 250, got %f", minS)
	}
	if maxS < 350 {
		t.Fatalf("expected max strike >= 350, got %f", maxS)
	}
}

func TestRoundStrikeStep(t *testing.T) {
	tests := []struct {
		input float64
		min   float64
		max   float64
	}{
		{0.5, 0.5, 0.5},
		{1.5, 1, 2},
		{5.0, 5, 5},
		{12.0, 10, 20},
	}
	for _, tt := range tests {
		got := roundStrikeStep(tt.input)
		if got < tt.min || got > tt.max {
			t.Fatalf("roundStrikeStep(%f) = %f, expected between %f and %f", tt.input, got, tt.min, tt.max)
		}
	}
}
