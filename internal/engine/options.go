package engine

import (
	"math"
	"time"
)

// OptionContract opsiyon zinciri satırı (Avrupa tipi Black–Scholes).
// Exercise: yalnızca vade (Avrupa); vade öncesi değer, teorik fiyat + Greeks ile izlenir.
type OptionContract struct {
	Symbol      string    `json:"symbol"`
	Type        string    `json:"type"` // CALL veya PUT
	StrikePrice float64   `json:"strike_price"`
	ExpiryDate  time.Time `json:"expiry_date"`
	Premium     float64   `json:"premium"`   // 1 hisse başına
	AskPrice    float64   `json:"ask_price"` // 1 kontrat = 100 hisse
	// Model (sabit r, hisse bazlı yıllık σ)
	RiskFreeRate       float64 `json:"risk_free_rate"`
	ImpliedVolatility  float64 `json:"implied_volatility"`
	Delta              float64 `json:"delta"`
	Gamma              float64 `json:"gamma"`
	Vega               float64 `json:"vega"`  // ∂V/∂σ (σ birim başına)
	Theta              float64 `json:"theta"` // takvim günü başına (genelde <0 uzun pozisyon)
	Rho                float64 `json:"rho"`   // ∂V/∂r (faiz birim başına)
}

// OptionsRiskFreeRate BS modelinde kullanılan yıllık risksiz faiz (sabit, simülasyon).
const OptionsRiskFreeRate = 0.045

// OptionImpliedAnnualVol hisse kataloğundaki günlük GBM σ → yıllık BS vol yaklaşımı.
func OptionImpliedAnnualVol(symbol string) float64 {
	ins, ok := InstrumentBySymbol(symbol)
	if !ok {
		return 0.35
	}
	ann := ins.Volatility * math.Sqrt(252)
	if ann < 0.14 {
		ann = 0.14
	}
	if ann > 1.4 {
		ann = 1.4
	}
	return ann
}

func normCDF(x float64) float64 {
	return 0.5 * (1.0 + math.Erf(x/math.Sqrt2))
}

func normPDF(x float64) float64 {
	return math.Exp(-0.5*x*x) / math.Sqrt(2*math.Pi)
}

func yearsToExpiry(expiry time.Time) float64 {
	sec := expiry.Sub(time.Now()).Seconds()
	if sec <= 0 {
		return 0
	}
	return sec / (365.25 * 24 * 3600)
}

func clampSigma(sigma float64) float64 {
	if sigma < 1e-4 {
		return 1e-4
	}
	if sigma > 5.0 {
		return 5.0
	}
	return sigma
}

// blackScholesPrice Avrupa call/put fiyatı (S,K>0, T≥0).
func blackScholesPrice(S, K, T, r, sigma float64, isCall bool) float64 {
	if S <= 0 || K <= 0 {
		return 0
	}
	if T <= 0 {
		if isCall {
			return math.Max(0, S-K)
		}
		return math.Max(0, K-S)
	}
	sig := clampSigma(sigma)
	sqrtT := math.Sqrt(T)
	d1 := (math.Log(S/K) + (r+0.5*sig*sig)*T) / (sig * sqrtT)
	d2 := d1 - sig*sqrtT
	disc := math.Exp(-r * T)
	if isCall {
		return S*normCDF(d1) - K*disc*normCDF(d2)
	}
	return K*disc*normCDF(-d2) - S*normCDF(-d1)
}

func blackScholesGreeks(S, K, T, r, sigma float64, isCall bool) (delta, gamma, vega, theta, rho float64) {
	if S <= 0 || K <= 0 || T <= 0 {
		return 0, 0, 0, 0, 0
	}
	sig := clampSigma(sigma)
	sqrtT := math.Sqrt(T)
	d1 := (math.Log(S/K) + (r+0.5*sig*sig)*T) / (sig * sqrtT)
	d2 := d1 - sig*sqrtT
	phi1 := normPDF(d1)
	disc := math.Exp(-r * T)

	gamma = phi1 / (S * sig * sqrtT)
	vega = S * phi1 * sqrtT

	if isCall {
		delta = normCDF(d1)
		theta = (-(S*phi1*sig)/(2*sqrtT) - r*K*disc*normCDF(d2)) / 365.25
		rho = K * T * disc * normCDF(d2)
	} else {
		delta = normCDF(d1) - 1
		theta = (-(S*phi1*sig)/(2*sqrtT) + r*K*disc*normCDF(-d2)) / 365.25
		rho = -K * T * disc * normCDF(-d2)
	}
	return delta, gamma, vega, theta, rho
}

func roundStrikeStep(raw float64) float64 {
	if raw <= 0.01 {
		return 0.01
	}
	exp10 := math.Pow(10, math.Floor(math.Log10(raw)))
	f := raw / exp10
	var m float64
	switch {
	case f <= 1.25:
		m = 1
	case f <= 3:
		m = 2
	case f <= 7:
		m = 5
	default:
		m = 10
	}
	return m * exp10
}

// strikeGridFromSpot ~%75–%125 bant; adım spot büyüklüğüne göre “şeffaf” (ör. 200$ → 5$ adım).
func strikeGridFromSpot(S float64) []float64 {
	if S <= 0 {
		return nil
	}
	low := S * 0.75
	high := S * 1.25
	targetSteps := 21.0
	rawStep := (high - low) / (targetSteps - 1)
	step := roundStrikeStep(rawStep)
	if step < 0.01 {
		step = 0.01
	}
	start := math.Ceil(low/step) * step
	var out []float64
	for k := start; k <= high+step*0.001; k += step {
		if k > 0 {
			out = append(out, math.Round(k*1e4)/1e4)
		}
	}
	if len(out) == 0 {
		out = append(out, math.Round(S*100)/100)
	}
	return out
}

// GenerateOptionChain spot etrafında geniş strike bandı + BS fiyat ve Greeks.
func GenerateOptionChain(symbol string, currentPrice float64, daysToExpiry int) []OptionContract {
	if daysToExpiry < 1 {
		daysToExpiry = 1
	}
	expiry := time.Now().AddDate(0, 0, daysToExpiry)
	T := yearsToExpiry(expiry)
	if T <= 0 {
		T = float64(daysToExpiry) / 365.25
	}
	sigma := OptionImpliedAnnualVol(symbol)
	r := OptionsRiskFreeRate
	strikes := strikeGridFromSpot(currentPrice)

	var chain []OptionContract
	for _, strike := range strikes {
		callPrem := blackScholesPrice(currentPrice, strike, T, r, sigma, true)
		cd, cg, cv, ct, cr := blackScholesGreeks(currentPrice, strike, T, r, sigma, true)
		chain = append(chain, OptionContract{
			Symbol:            symbol,
			Type:              "CALL",
			StrikePrice:       strike,
			ExpiryDate:        expiry,
			Premium:           callPrem,
			AskPrice:          callPrem * 100.0,
			RiskFreeRate:      r,
			ImpliedVolatility: sigma,
			Delta:             cd,
			Gamma:             cg,
			Vega:              cv,
			Theta:             ct,
			Rho:               cr,
		})

		putPrem := blackScholesPrice(currentPrice, strike, T, r, sigma, false)
		pd, pg, pv, pt, pr := blackScholesGreeks(currentPrice, strike, T, r, sigma, false)
		chain = append(chain, OptionContract{
			Symbol:            symbol,
			Type:              "PUT",
			StrikePrice:       strike,
			ExpiryDate:        expiry,
			Premium:           putPrem,
			AskPrice:          putPrem * 100.0,
			RiskFreeRate:      r,
			ImpliedVolatility: sigma,
			Delta:             pd,
			Gamma:             pg,
			Vega:              pv,
			Theta:             pt,
			Rho:               pr,
		})
	}
	return chain
}

// CalculateSingleOptionPremium vadeye kalan süreye göre BS primi (hisse başına).
func CalculateSingleOptionPremium(symbol string, currentPrice, strikePrice float64, expiry time.Time, contractType string) float64 {
	T := yearsToExpiry(expiry)
	if T <= 0 {
		T = 1.0 / 365.25
	}
	sigma := OptionImpliedAnnualVol(symbol)
	isCall := contractType != "PUT"
	return blackScholesPrice(currentPrice, strikePrice, T, OptionsRiskFreeRate, sigma, isCall)
}
