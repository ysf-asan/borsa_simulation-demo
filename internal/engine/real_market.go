package engine

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type finnhubQuote struct {
	C float64 `json:"c"`
}

var (
	realAssetsMu sync.RWMutex
	realAssets   = make(map[string]float64)

	demoMu       sync.Mutex
	demoPrices   = make(map[string]float64)
	demoWarnOnce sync.Once
)

// OnRealMarketTick gerçek piyasa fiyatı güncellendiğinde dış katmana callback.
var OnRealMarketTick func(symbol string, price float64)

// RealAssetSymbols takip edilen gerçek dünya varlıkları.
var RealAssetSymbols = []string{"XAUUSD", "XAGUSD", "USDTRY", "SPY", "QQQ", "DIA"}

// Finnhub’da sırayla denenecek sembol takma adları (ücretsiz planda biri çalışmayabilir).
var finnhubSymbolCandidates = map[string][]string{
	"XAUUSD": {"OANDA:XAU_USD", "FOREXCOM:XAUUSD", "IC MARKETS:XAUUSD"},
	"XAGUSD": {"OANDA:XAG_USD", "FOREXCOM:XAGUSD", "IC MARKETS:XAGUSD"},
	"USDTRY": {"OANDA:USD_TRY", "FX_IDC:USDTRY", "FOREXCOM:USDTRY"},
	"SPY":    {"SPY"},
	"QQQ":    {"QQQ"},
	"DIA":    {"DIA"},
}

// Demo başlangıç kotasyonları (API yok / kotasyon gelmezse arayüz boş kalmasın).
var demoPriceSeeds = map[string]float64{
	"XAUUSD": 2650.0,
	"XAGUSD": 31.0,
	"USDTRY": 34.20,
	"SPY":    545.0,
	"QQQ":    475.0,
	"DIA":    410.0,
}

func GetRealAssetsSnapshot() map[string]float64 {
	realAssetsMu.RLock()
	defer realAssetsMu.RUnlock()
	out := make(map[string]float64, len(realAssets))
	for k, v := range realAssets {
		out[k] = v
	}
	return out
}

func GetRealAssetPrice(symbol string) (float64, bool) {
	realAssetsMu.RLock()
	defer realAssetsMu.RUnlock()
	p, ok := realAssets[NormalizeSymbol(symbol)]
	return p, ok
}

func setRealAssetPrice(symbol string, price float64) {
	realAssetsMu.Lock()
	realAssets[NormalizeSymbol(symbol)] = price
	realAssetsMu.Unlock()
}

func emitRealTick(symbol string, price float64) {
	if OnRealMarketTick != nil && price > 0 {
		OnRealMarketTick(symbol, price)
	}
}

func envBool(key string, defaultTrue bool) bool {
	s := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if s == "" {
		return defaultTrue
	}
	return s == "1" || s == "true" || s == "yes" || s == "on"
}

func parseMarketInterval() time.Duration {
	s := strings.TrimSpace(os.Getenv("BORSA_REAL_MARKET_INTERVAL"))
	if s == "" {
		return 5 * time.Minute
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 10*time.Second {
		return 5 * time.Minute
	}
	return d
}

func fetchFinnhubQuote(client *http.Client, token, remoteSymbol string) (float64, error) {
	u := "https://finnhub.io/api/v1/quote?symbol=" + url.QueryEscape(remoteSymbol) + "&token=" + url.QueryEscape(token)
	resp, err := client.Get(u)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var data finnhubQuote
	if err := json.Unmarshal(body, &data); err != nil {
		return 0, err
	}
	if data.C <= 0 {
		return 0, fmt.Errorf("boş kotasyon (c=%v)", data.C)
	}
	return data.C, nil
}

func tryFinnhubForSymbol(client *http.Client, token, sym string) (float64, string, error) {
	cands := finnhubSymbolCandidates[sym]
	if len(cands) == 0 {
		cands = []string{sym}
	}
	var lastErr error
	for _, remote := range cands {
		p, err := fetchFinnhubQuote(client, token, remote)
		if err == nil && p > 0 {
			return p, remote, nil
		}
		lastErr = err
	}
	return 0, "", lastErr
}

func ensureDemoSeed(sym string) float64 {
	demoMu.Lock()
	defer demoMu.Unlock()
	if p, ok := demoPrices[sym]; ok && p > 0 {
		return p
	}
	seed := demoPriceSeeds[sym]
	if seed <= 0 {
		seed = 1
	}
	demoPrices[sym] = seed
	return seed
}

// demoTick küçük rastgele yürüyüş — “oynak” gösterim (yalnızca demo kotasyon modunda).
func demoTick(sym string) float64 {
	demoMu.Lock()
	defer demoMu.Unlock()
	p := demoPrices[sym]
	if p <= 0 {
		p = demoPriceSeeds[sym]
	}
	if p <= 0 {
		p = 1
	}
	// ~±0.15% Gaussian
	z := rand.NormFloat64()
	next := p * (1.0 + z*0.0015)
	if next < 0.01 {
		next = 0.01
	}
	demoPrices[sym] = next
	return next
}

func applyFallbackForMissing(apiKey string, forceDemo bool) {
	fallback := envBool("BORSA_REAL_MARKET_FALLBACK", true)
	if !fallback && !forceDemo {
		return
	}
	for _, sym := range RealAssetSymbols {
		realAssetsMu.RLock()
		cur := realAssets[sym]
		realAssetsMu.RUnlock()
		if cur > 0 && !forceDemo {
			continue
		}
		demoWarnOnce.Do(func() {
			if apiKey == "" {
				fmt.Println("ℹ️ Döviz/maden: BORSA_FINNHUB_API_KEY yok — demo kotasyonlar kullanılıyor (BORSA_REAL_MARKET_FALLBACK=0 ile kapatılabilir).")
			} else {
				fmt.Println("ℹ️ Döviz/maden: Finnhub’dan kotasyon alınamadı — eksik semboller demo ile dolduruluyor.")
			}
		})
		px := demoTick(sym)
		setRealAssetPrice(sym, px)
		emitRealTick(sym, px)
	}
}

// StartRealMarketDataFetcher Finnhub (varsa) + isteğe bağlı demo yedek ile XAU/XAG/USDTRY günceller.
func StartRealMarketDataFetcher() {
	interval := parseMarketInterval()
	apiKey := strings.TrimSpace(os.Getenv("BORSA_FINNHUB_API_KEY"))
	forceDemo := envBool("BORSA_REAL_MARKET_DEMO", false)
	if forceDemo {
		fmt.Println("🧪 BORSA_REAL_MARKET_DEMO=1 — sadece sentetik döviz/maden kotasyonları.")
	}

	client := &http.Client{Timeout: 20 * time.Second}

	for {
		tick := interval
		if forceDemo || apiKey == "" {
			if tick > 60*time.Second {
				tick = 60 * time.Second
			}
		}
		if forceDemo {
			for _, sym := range RealAssetSymbols {
				ensureDemoSeed(sym)
				px := demoTick(sym)
				setRealAssetPrice(sym, px)
				emitRealTick(sym, px)
			}
			time.Sleep(tick)
			continue
		}

		if apiKey == "" {
			applyFallbackForMissing("", true)
			time.Sleep(tick)
			continue
		}

		for _, sym := range RealAssetSymbols {
			px, remote, err := tryFinnhubForSymbol(client, apiKey, sym)
			if err != nil || px <= 0 {
				fmt.Printf("⚠️ Finnhub kotasyon yok (%s, denenen=%v): %v\n", sym, finnhubSymbolCandidates[sym], err)
				continue
			}
			setRealAssetPrice(sym, px)
			emitRealTick(sym, px)
			if remote != "" {
				fmt.Printf("   ✓ %s ← %s = %.4f\n", sym, remote, px)
			}
		}

		applyFallbackForMissing(apiKey, false)
		time.Sleep(interval)
	}
}
