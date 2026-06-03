package engine

import "strings"

// Instrument simülasyondaki bir hisse: GBM volatilitesi ve drift eğimi.
type Instrument struct {
	Symbol       string  `json:"symbol"`
	Name         string  `json:"name"`
	TotalShares  int     `json:"total_shares"`
	InitialPrice float64 `json:"initial_price"`
	Volatility   float64 `json:"volatility"`
	DriftSkew    float64 `json:"-"`
	VolatilityClass string `json:"volatility_class"`
	VolatilityNote  string `json:"volatility_note"`
}

// DefaultSymbol varsayılan seçim.
const DefaultSymbol = "ANAAIR"

var instruments = []Instrument{
	{
		Symbol: "ANAAIR", Name: "Anatolia Havacılık A.Ş.", TotalShares: 1_000_000, InitialPrice: 300,
		Volatility: 0.022, DriftSkew: -0.005,
		VolatilityClass: "orta", VolatilityNote: "Turizm ve yakıt — döngüsel",
	},
	// Siber güvenlik & bulut
	{
		Symbol: "VANGUARD", Name: "Vanguard Siber Güvenlik A.Ş.", TotalShares: 420_000, InitialPrice: 248,
		Volatility: 0.028, DriftSkew: 0.005,
		VolatilityClass: "yüksek", VolatilityNote: "Siber olay / sızıntı haberlerine aşırı duyarlı",
	},
	{
		Symbol: "PHALANX", Name: "Phalanx Bulut Çözümleri A.Ş.", TotalShares: 510_000, InitialPrice: 176,
		Volatility: 0.022, DriftSkew: 0.01,
		VolatilityClass: "orta", VolatilityNote: "B2B SaaS — müşteri kaybı ve kesinti haberleri",
	},
	// Yarı iletken & AI
	{
		Symbol: "NEXUS", Name: "Nexus Çip Teknolojileri A.Ş.", TotalShares: 380_000, InitialPrice: 412,
		Volatility: 0.038, DriftSkew: 0.012,
		VolatilityClass: "yüksek", VolatilityNote: "Ambargo ve tedarik şoku riski",
	},
	{
		Symbol: "SYNAPSE", Name: "Synapse Yapay Zeka A.Ş.", TotalShares: 290_000, InitialPrice: 198,
		Volatility: 0.042, DriftSkew: 0.015,
		VolatilityClass: "yüksek", VolatilityNote: "AI duyuruları ve regülasyon spekülasyonu",
	},
	// Enerji & batarya
	{
		Symbol: "VOLTCELL", Name: "Volt Hücre ve Batarya Sanayi A.Ş.", TotalShares: 620_000, InitialPrice: 134,
		Volatility: 0.026, DriftSkew: 0.006,
		VolatilityClass: "orta", VolatilityNote: "Fabrika / lityum fiyatı haberleri",
	},
	{
		Symbol: "AEGIS", Name: "Aegis Yenilenebilir Enerji A.Ş.", TotalShares: 720_000, InitialPrice: 92,
		Volatility: 0.014, DriftSkew: 0.018,
		VolatilityClass: "düşük", VolatilityNote: "Uzun vadeli PPA — görece defansif",
	},
	// Madencilik
	{
		Symbol: "TERRA", Name: "Terra Nadir Madencilik A.Ş.", TotalShares: 450_000, InitialPrice: 156,
		Volatility: 0.030, DriftSkew: 0,
		VolatilityClass: "yüksek", VolatilityNote: "Grev, rezerv, ihracat kotası — sektör kırılgan",
	},
	{
		Symbol: "IRONCLAD", Name: "Ironclad Savunma Sistemleri A.Ş.", TotalShares: 340_000, InitialPrice: 267,
		Volatility: 0.024, DriftSkew: 0.022,
		VolatilityClass: "orta", VolatilityNote: "Jeopolitik gerginlikte prim; barış sürecinde düzeltme",
	},
	// Yerel / geniş katalog (önceki sürümden; DB’de mevcut pozisyonlarla uyum)
	{
		Symbol: "GUCBOR", Name: "Güçlü Borsa Holding A.Ş.", TotalShares: 800_000, InitialPrice: 185,
		Volatility: 0.0075, DriftSkew: 0.028,
		VolatilityClass: "düşük", VolatilityNote: "Düşük volatilite, güçlü bilanço",
	},
	{
		Symbol: "DEMKIM", Name: "Demir Kimya Sanayi A.Ş.", TotalShares: 600_000, InitialPrice: 142,
		Volatility: 0.008, DriftSkew: 0.022,
		VolatilityClass: "düşük", VolatilityNote: "Düşük volatilite, istikrarlı nakit akışı",
	},
	{
		Symbol: "TEKNOA", Name: "Tekno A.Ş.", TotalShares: 750_000, InitialPrice: 95,
		Volatility: 0.020, DriftSkew: 0,
		VolatilityClass: "orta", VolatilityNote: "Orta volatilite, teknoloji",
	},
	{
		Symbol: "LOJIST", Name: "Lojistik A.Ş.", TotalShares: 900_000, InitialPrice: 68,
		Volatility: 0.019, DriftSkew: 0,
		VolatilityClass: "orta", VolatilityNote: "Orta volatilite, döngüsel sektör",
	},
	{
		Symbol: "SPEKUL", Name: "Spekülatif Yatırım A.Ş.", TotalShares: 400_000, InitialPrice: 28,
		Volatility: 0.052, DriftSkew: -0.008,
		VolatilityClass: "yüksek", VolatilityNote: "Yüksek volatilite, agresif fiyat hareketi",
	},
}

// AllInstruments katalog sırasıyla.
func AllInstruments() []Instrument {
	out := make([]Instrument, len(instruments))
	copy(out, instruments)
	return out
}

// NormalizeSymbol URL / form girdisi için büyük harf sembol.
func NormalizeSymbol(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

// InstrumentBySymbol sembol yoksa ok=false (büyük harf beklenir).
func InstrumentBySymbol(symbol string) (Instrument, bool) {
	symbol = NormalizeSymbol(symbol)
	for _, ins := range instruments {
		if ins.Symbol == symbol {
			return ins, true
		}
	}
	return Instrument{}, false
}
