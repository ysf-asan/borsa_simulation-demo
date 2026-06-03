package aiinvestor

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"strings"
	"time"

	"borsa-oyunu/internal/engine"
)

type deepseekDecision struct {
	Symbol   string `json:"symbol"`
	Action   string `json:"action"`
	Quantity int    `json:"quantity"`
}

func RunLoop(interval time.Duration) {
	key := strings.TrimSpace(os.Getenv("BORSA_DEEPSEEK_API_KEY"))
	if key == "" {
		log.Println("ℹ️ AI yatırımcı: BORSA_DEEPSEEK_API_KEY yok, döngü kapalı.")
		return
	}
	if interval < 8*time.Second {
		interval = 8 * time.Second
	}
	log.Printf("🤖 AI yatırımcı (DeepSeek) aktif: her %s emir değerlendirmesi.", interval)
	t := time.NewTicker(interval)
	defer t.Stop()
	for range t.C {
		runOne(key)
	}
}

func runOne(apiKey string) {
	d, err := askDeepseek(apiKey)
	if err != nil {
		log.Printf("ai yatırımcı deepseek: %v", err)
		return
	}
	sym := engine.NormalizeSymbol(d.Symbol)
	if _, ok := engine.InstrumentBySymbol(sym); !ok {
		return
	}
	if d.Action != "AL" && d.Action != "SAT" {
		return
	}
	if d.Quantity < 1 {
		d.Quantity = rand.IntN(15) + 5
	}
	ob, ok := engine.Book(sym)
	if !ok {
		return
	}
	total, execQty := ob.ProcessMarketOrder(d.Action, d.Quantity)
	if execQty > 0 {
		log.Printf("🤖 AI yatırımcı işlem: %s %s %d lot (%.2f)", d.Action, sym, execQty, total)
	}
}

func askDeepseek(apiKey string) (deepseekDecision, error) {
	snapshot := engine.SnapshotPrices()
	type row struct {
		Symbol string  `json:"symbol"`
		Price  float64 `json:"price"`
	}
	rows := make([]row, 0, len(snapshot))
	for s, p := range snapshot {
		rows = append(rows, row{Symbol: s, Price: p})
	}
	pricesJSON, _ := json.Marshal(rows)
	body := map[string]interface{}{
		"model": "deepseek-chat",
		"messages": []map[string]string{
			{"role": "system", "content": "Sen kısa vadeli simülasyon yatırımcısısın. Sadece JSON yanıt ver."},
			{"role": "user", "content": "Aşağıdaki fiyat görünümüne göre tek işlem öner. Sadece JSON: {\"symbol\":\"...\",\"action\":\"AL|SAT\",\"quantity\":5..30}\nFiyatlar: " + string(pricesJSON)},
		},
		"temperature": 0.7,
	}
	raw, _ := json.Marshal(body)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.deepseek.com/v1/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return deepseekDecision{}, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return deepseekDecision{}, err
	}
	defer res.Body.Close()
	var wrap struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(res.Body).Decode(&wrap); err != nil {
		return deepseekDecision{}, err
	}
	if len(wrap.Choices) == 0 {
		return deepseekDecision{}, nil
	}
	txt := strings.TrimSpace(wrap.Choices[0].Message.Content)
	txt = strings.TrimPrefix(txt, "```json")
	txt = strings.TrimPrefix(txt, "```")
	txt = strings.TrimSuffix(txt, "```")
	txt = strings.TrimSpace(txt)
	var out deepseekDecision
	if err := json.Unmarshal([]byte(txt), &out); err != nil {
		return deepseekDecision{}, err
	}
	return out, nil
}
