package ainews

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"

	"borsa-oyunu/internal/aifundamentals"
	"borsa-oyunu/internal/engine"
)

// PoolItem tek haber satırı (AI + DB ile hizalı).
type PoolItem struct {
	Headline string            `json:"headline"`
	Lead     string            `json:"lead"`
	Sectors  []string          `json:"sectors"`
	Impacts  []SymbolImpact    `json:"impacts"`
	Raw      json.RawMessage   `json:"-"`
}

// SymbolImpact hisse bazlı göreli fiyat etkisi [-0.5, 0.5] (ör. 0.1 ≈ %+10).
type SymbolImpact struct {
	Symbol  string  `json:"symbol"`
	Impact  float64 `json:"impact"`
}

const newsSchemaPrompt = `Yeraltı borsası simülasyonu için TEK bir JSON nesnesi döndür. Anahtar: "news" — değeri tam 10 öğelik dizi.
Her öğe şu alanlara sahip olsun:
- headline: string — genel/makro olay başlığı (kısa Türkçe, kurgu). Hisse veya şirket sembolü/geçmiş kod adı içerme.
- lead: string — 1-2 cümle genel etkiden bahset. Hangi hisselerin etkilendiğini veya sembol adlarını yazma.
- sectors: string dizisi — ilgili etiketler: "siber", "çip", "enerji", "savunma", "maden", "havacılık", "genel" vb.
- impacts: dizi; her eleman { "symbol": "SEMOL", "impact": sayı }. impact mutlaka -0.50 ile +0.50 arasında (fiyat çarpanı: yeni_fiyat ≈ eski_fiyat * (1+impact)).
Semboller SADECE şu listeden seçilsin (büyük harf): %s
Her haber en az bir hisseyi etkilemeli; fakat headline/lead içinde hisse adı paylaşma.
Sadece ham JSON; markdown yok.`

// FetchNewsPoolBatch Gemini ile 10 haberlik havuz üretir.
func FetchNewsPoolBatch(ctx context.Context, cfg aifundamentals.Config) ([]PoolItem, []byte, error) {
	var symList []string
	for _, ins := range engine.AllInstruments() {
		symList = append(symList, ins.Symbol)
	}
	symbolsJoined := strings.Join(symList, ", ")

	userText := fmt.Sprintf(
		`Siber güvenlik, çip/yarı iletken & yapay zeka, enerji ve batarya sektörlerine ağırlık ver.
Haberleri şirket-odaklı değil; regülasyon, teşvik, gümrük, jeopolitik, kamu yatırımı, arz-talep ve tedarik zinciri gibi makro temalarda üret.
Örnek ton: "ABD hükümeti uranyuma yatırım programı açıkladı."

%s`,
		fmt.Sprintf(newsSchemaPrompt, symbolsJoined),
	)

	raw, err := aifundamentals.GeminiGenerateJSON(ctx, cfg,
		"Sen kurgu finans haberleri üreten bir simülasyon yazarısın. Yalnızca geçerli JSON döndürürsün.",
		userText,
	)
	if err != nil {
		return nil, nil, err
	}

	var wrap struct {
		News []struct {
			Headline string           `json:"headline"`
			Lead     string           `json:"lead"`
			Sectors  []string         `json:"sectors"`
			Impacts  []SymbolImpact   `json:"impacts"`
		} `json:"news"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, raw, fmt.Errorf("news json: %w", err)
	}
	if len(wrap.News) == 0 {
		return nil, raw, fmt.Errorf("news dizisi boş")
	}

	out := make([]PoolItem, 0, len(wrap.News))
	symbolSet := make(map[string]struct{}, len(symList))
	for _, s := range symList {
		symbolSet[s] = struct{}{}
	}
	for _, n := range wrap.News {
		if strings.TrimSpace(n.Headline) == "" {
			continue
		}
		line, _ := json.Marshal(n)
		headline := stripSymbolsFromNewsText(strings.TrimSpace(n.Headline), symbolSet)
		lead := stripSymbolsFromNewsText(strings.TrimSpace(n.Lead), symbolSet)
		item := PoolItem{
			Headline: headline,
			Lead:     lead,
			Sectors:  n.Sectors,
			Impacts:  normalizeImpacts(n.Impacts),
			Raw:      json.RawMessage(line),
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil, raw, fmt.Errorf("geçerli haber satırı yok")
	}
	return out, raw, nil
}

func normalizeImpacts(in []SymbolImpact) []SymbolImpact {
	var out []SymbolImpact
	for _, im := range in {
		sym := engine.NormalizeSymbol(im.Symbol)
		if _, ok := engine.InstrumentBySymbol(sym); !ok {
			continue
		}
		v := im.Impact
		if v > 0.5 {
			v = 0.5
		}
		if v < -0.5 {
			v = -0.5
		}
		v = rebalanceImpact(v)
		out = append(out, SymbolImpact{Symbol: sym, Impact: v})
	}
	if len(out) == 0 {
		// Geçersiz sembol yüzünden boş kaldıysa varsayılan hissede küçük bir şok üret.
		out = append(out, SymbolImpact{Symbol: engine.DefaultSymbol, Impact: rebalanceImpact(0)})
	}
	return out
}

func rebalanceImpact(v float64) float64 {
	sign := 1.0
	if v < 0 {
		sign = -1.0
	} else if math.Abs(v) <= 1e-9 && rand.Float64() < 0.5 {
		sign = -1.0
	}

	r := rand.Float64()
	absTarget := 0.02 + rand.Float64()*0.01 // varsayılan: %2-%3 (sık)
	if r >= 0.78 && r < 0.95 {
		absTarget = 0.03 + rand.Float64()*0.03 // %3-%6 (ara sıra)
	} else if r >= 0.95 {
		absTarget = 0.06 + rand.Float64()*0.08 // %6-%14 (nadir)
	}

	out := sign * absTarget
	if out > 0.5 {
		return 0.5
	}
	if out < -0.5 {
		return -0.5
	}
	return out
}

func stripSymbolsFromNewsText(s string, symbols map[string]struct{}) string {
	if s == "" || len(symbols) == 0 {
		return s
	}
	parts := strings.Fields(s)
	for i, p := range parts {
		clean := strings.Trim(strings.ToUpper(p), ".,;:!?()[]{}\"'`")
		if _, ok := symbols[clean]; ok {
			parts[i] = "ilgili şirketler"
		}
	}
	return strings.Join(parts, " ")
}
