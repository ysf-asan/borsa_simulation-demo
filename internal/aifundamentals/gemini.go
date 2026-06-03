package aifundamentals

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Config Google Gemini generateContent uç noktası.
type Config struct {
	APIKey     string
	BaseURL    string // örn. https://generativelanguage.googleapis.com (sonek /v1beta eklenir)
	Model      string // örn. gemini-2.0-flash
	HTTPClient *http.Client
}

// ConfigFromEnv BORSA_GEMINI_API_KEY veya GEMINI_API_KEY.
func ConfigFromEnv() Config {
	key := strings.TrimSpace(os.Getenv("BORSA_GEMINI_API_KEY"))
	if key == "" {
		key = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	}
	base := strings.TrimSpace(os.Getenv("BORSA_GEMINI_BASE_URL"))
	if base == "" {
		base = "https://generativelanguage.googleapis.com"
	}
	base = strings.TrimRight(base, "/")
	model := strings.TrimSpace(os.Getenv("BORSA_GEMINI_MODEL"))
	if model == "" {
		// gemini-1.5-flash çoğu hesapta v1beta'ta 404 (model kaldırıldı). Güncel kararlı sürüm: 2.5 ailesi.
		model = "gemini-2.5-flash"
	}
	return Config{
		APIKey:  key,
		BaseURL: base,
		Model:   model,
		HTTPClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

// SchemaPrompt AI'ın üreteceği JSON alanlarının tam listesi (tablo ile birebir).
const SchemaPrompt = `Aşağıdaki anahtarlarla TEK bir JSON nesnesi döndür. Ek açıklama, markdown veya kod bloğu kullanma; yalnızca ham JSON.
Alanlar (hepsi mantıklı ve birbiriyle tutarlı olsun; tutarlılık için TTM = son 12 ay):
- currency: string, örn. "USD"
- fiscal_period_label: string, örn. "TTM · Q2 2026" veya oyun içi dönem etiketi
- market_cap: number — şimdilik yaklaşık fiyat × dolaşımdaki pay; sistem kayıtta düzeltebilir, yine de makul tut
- enterprise_value: number — kabaca market_cap + total_debt - cash (veya sektöre uygun)
- total_revenue_ttm: number — brüt gelir (TTM)
- net_income_ttm: number — net kar (TTM)
- ebitda_ttm: number — EBITDA (TTM)
- total_debt: number — toplam finansal borç
- cash_and_equivalents: number — nakit ve nakit benzerleri
- total_assets: number — toplam varlıklar
- total_equity: number — özkaynak
- employees: integer — tahmini çalışan sayısı (>0)
- gross_margin_pct: number — brüt kar marjı 0–1 arası (örn. 0.42)
- net_margin_pct: number — net kar marjı 0–1 arası
- debt_to_equity: number — borç/özkaynak oranı (toplam_borç / max(özkaynak, küçük pozitif))
- current_ratio: number — cari oran (dönen varlık / kısa vadeli yükümlülük mantığı; 0.8–3 arası makul)
- ai_summary: string — Türkçe 2–4 cümle; bilanço ve operasyonel durumu özetle (oyun içi kurgu).`

// GeminiGenerateJSON systemInstruction + kullanıcı metni ile generateContent çağırır; yanıt gövdesi geçerli JSON olmalı.
func GeminiGenerateJSON(ctx context.Context, cfg Config, systemInstruction, userText string) ([]byte, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("BORSA_GEMINI_API_KEY veya GEMINI_API_KEY tanımlı değil")
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 120 * time.Second}
	}

	body := map[string]interface{}{
		"systemInstruction": map[string]interface{}{
			"parts": []map[string]string{{"text": systemInstruction}},
		},
		"contents": []map[string]interface{}{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": userText}},
			},
		},
		"generationConfig": map[string]interface{}{
			"temperature":      0.35,
			"responseMimeType": "application/json",
		},
	}

	rawBody, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	u, err := url.Parse(cfg.BaseURL + "/v1beta/models/" + url.PathEscape(cfg.Model) + ":generateContent")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("key", cfg.APIKey)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(rawBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", cfg.APIKey)

	res, err := cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	respBytes, _ := io.ReadAll(res.Body)
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		msg := parseGeminiErrorBody(respBytes)
		if msg != "" {
			return nil, fmt.Errorf("gemini http %d: %s", res.StatusCode, msg)
		}
		return nil, fmt.Errorf("gemini http %d: %s", res.StatusCode, truncate(string(respBytes), 500))
	}

	var envelope struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		Error *struct {
			Message string `json:"message"`
			Code    int    `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(respBytes, &envelope); err != nil {
		return nil, fmt.Errorf("cevap json: %w", err)
	}
	if envelope.Error != nil && envelope.Error.Message != "" {
		return nil, fmt.Errorf("gemini api: %s", envelope.Error.Message)
	}
	if len(envelope.Candidates) == 0 {
		return nil, fmt.Errorf("boş candidates")
	}
	var content string
	for _, p := range envelope.Candidates[0].Content.Parts {
		content += p.Text
	}
	content = strings.TrimSpace(content)
	content = extractJSONObject(content)
	if !json.Valid([]byte(content)) {
		return nil, fmt.Errorf("geçersiz json içerik: %s", truncate(content, 200))
	}
	return []byte(content), nil
}

// FetchFundamentalsJSON şirket bağlamına göre Gemini'den bilanço JSON'u alır.
func FetchFundamentalsJSON(ctx context.Context, cfg Config, symbol, companyName, sector string, totalShares int, currentPrice float64) ([]byte, error) {
	userText := fmt.Sprintf(
		`Şirket sembolü: %s
Şirket adı: %s
Sektör / segment: %s
İhraç edilen hisse adedi (dolaşım): %d
Hisse fiyatı (şu an): %.2f %s

Bu verilere ve sektör normlarına uygun, oyun/simülasyon için tutarlı bir finansal tablo üret.
%s`,
		symbol, companyName, sector, totalShares, currentPrice, "USD", SchemaPrompt,
	)
	return GeminiGenerateJSON(ctx, cfg,
		"Sen bir finansal simülasyon motorusun. Yalnızca geçerli JSON döndürürsün; başka metin veya markdown yok.",
		userText,
	)
}

func parseGeminiErrorBody(b []byte) string {
	var wrap struct {
		Error struct {
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}
	if json.Unmarshal(b, &wrap) != nil || wrap.Error.Message == "" {
		return ""
	}
	if wrap.Error.Status != "" {
		return wrap.Error.Message + " (" + wrap.Error.Status + ")"
	}
	return wrap.Error.Message
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func extractJSONObject(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimPrefix(s, "json")
		s = strings.TrimSpace(s)
		if i := strings.LastIndex(s, "```"); i > 0 {
			s = strings.TrimSpace(s[:i])
		}
	}
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return strings.TrimSpace(s[start : end+1])
	}
	return s
}
