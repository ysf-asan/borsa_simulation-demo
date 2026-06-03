package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"borsa-oyunu/internal/api"
	"borsa-oyunu/internal/aiinvestor"
	"borsa-oyunu/internal/config"
	"borsa-oyunu/internal/database"
	"borsa-oyunu/internal/engine"
)

func main() {
	fmt.Println("--- Yeraltı Borsası Sunucusu Başlatılıyor ---")

	config.LoadLocalEnvFiles()

	// Opsiyonel PostgreSQL: BORSA_DB_HOST, BORSA_DB_USER, BORSA_DB_PASS (veya borsa.env / .env)
	if h := os.Getenv("BORSA_DB_HOST"); h != "" {
		u := os.Getenv("BORSA_DB_USER")
		p := os.Getenv("BORSA_DB_PASS")
		dbName := strings.TrimSpace(os.Getenv("BORSA_DB_NAME"))
		if dbName == "" {
			dbName = "postgres"
		}
		database.EnsureDatabase(h, u, p, dbName)
		database.ConnectDB(h, u, p, dbName)
		fmt.Printf("🗄️  PostgreSQL veritabanı: %s\n", dbName)
		database.SetupTables()
		database.StartTradeTickWriter()
		go func() {
			t := time.NewTicker(10 * time.Minute)
			defer t.Stop()
			for range t.C {
				database.RunPctReferenceMaintenance()
			}
		}()
		fundInterval := time.Hour
		if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv("BORSA_FUNDAMENTALS_INTERVAL"))); err == nil && d > 0 {
			fundInterval = d
		}
		go database.RunFundamentalsRefreshLoop(fundInterval)

		newsPoolEvery := 12 * time.Hour
		if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv("BORSA_NEWS_POOL_INTERVAL"))); err == nil && d > 0 {
			newsPoolEvery = d
		}
		go database.RunNewsPoolFillLoop(newsPoolEvery)

		newsCastEvery := 7 * time.Minute
		if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv("BORSA_NEWS_BROADCAST_INTERVAL"))); err == nil && d > 0 {
			newsCastEvery = d
		}
		go api.RunNewsBroadcastLoop(newsCastEvery)
	} else {
		fmt.Println("ℹ️  PostgreSQL kapalı: BORSA_DB_HOST yok.")
		fmt.Println("   → Proje kökünde borsa.env veya .env oluşturun (şablon: borsa.env.example) ya da ortam değişkeni verin.")
		fmt.Println("   → DB olmadan: bellek içi cüzdan (paper) + emir tahtası çalışır; companies/users kalıcı olmaz.")
	}

	engine.OnTradeFill = func(symbol string, price float64, volume int) {
		if database.DB != nil {
			database.EnqueueTradeTick(symbol, price, volume)
		}
		api.BroadcastTradePrint(symbol, price, volume)
	}
	engine.OnRealMarketTick = func(symbol string, price float64) {
		if database.DB != nil {
			_, _ = database.DB.Exec(`INSERT INTO real_market_history (symbol, price) VALUES ($1, $2)`, symbol, price)
		}
	}

	// Rastgelelik (GBM ve Botlar için)
	engine.InitRand()

	// 1. Her hisse için tahta + piyasa yapıcı (sembol başına volatilite)
	for _, ins := range engine.AllInstruments() {
		price := ins.InitialPrice
		if database.DB != nil {
			if p, ok, err := database.GetCompanyCurrentPrice(ins.Symbol); err == nil && ok {
				price = p
				fmt.Printf("📊 Tahta başlangıç fiyatı DB'den: %s = %.2f\n", ins.Symbol, p)
			}
		}
		ob := engine.RegisterBook(ins.Symbol, price)
		go engine.StartMarketMaker(ob, ins.Volatility, ins.DriftSkew)
	}

	// 2. Motorun fiyat güncellemelerini WebSocket'e taşıyacak köprüyü başlat
	go api.ListenToEngine()
	go aiinvestor.RunLoop(20 * time.Second)
	go engine.StartRealMarketDataFetcher()

	// 3. Mesaj dağıtıcıyı başlat
	go api.HandleMessages()

	// Paper mod limit emir izleyicisi (DB yokken çalışır)
	api.InitPaperLimitWatcher()

	// 4. WebSocket + hisse API + statik terminal
	http.HandleFunc("/ws", api.HandleConnections)
	http.HandleFunc("/api/companies", api.HandleCompanies)
	http.HandleFunc("/api/company/", api.HandleCompanyProfile)
	http.HandleFunc("/api/instruments", api.HandleInstruments)
	http.HandleFunc("/api/real-assets", api.HandleRealAssets)
	http.HandleFunc("/api/candles", api.HandleCandles)
	http.HandleFunc("/api/portfolio", api.HandlePortfolio)
	http.HandleFunc("/api/orderbook", api.HandleOrderBook)
	http.HandleFunc("/api/options/chain", api.HandleOptionsChain)
	http.HandleFunc("/api/options/buy", api.HandleOptionsBuy)
	http.HandleFunc("/api/options/sell", api.HandleOptionsSell)
	http.HandleFunc("/api/chart-drawings", api.HandleChartDrawings)
	http.HandleFunc("/api/news/recent", api.HandleNewsRecent)
	http.HandleFunc("/", serveFrontend)

	fmt.Println("📡 Sunucu 8080 — http://localhost:8080/")
	fmt.Println("   GET  /api/portfolio?user_id=1")
	fmt.Println("   GET  /api/orderbook?symbol=ANAAIR&levels=12")
	fmt.Println("   GET  /api/options/chain?symbol=ANAAIR&days=30")
	fmt.Println("   POST /api/options/buy")
	fmt.Println("   POST /api/options/sell")
	fmt.Println("   GET  /api/company/ANAAIR — şirket profili")
	fmt.Println("   GET  /anaair — şirket sayfası (HTML)")
	fmt.Println("   GET  /api/instruments — katalog")
	fmt.Println("   GET  /api/candles?symbol=ANAAIR&limit=50")
	fmt.Println("   GET/PUT /api/chart-drawings?user_id=1&symbol=ANAAIR — grafik çizimleri")
	fmt.Println("   POST /api/companies — admin JSON")
	fmt.Println("   AI bilanço (Gemini): BORSA_GEMINI_API_KEY + BORSA_FUNDAMENTALS_INTERVAL (varsayılan 1h)")
	fmt.Println("   Haber havuzu: BORSA_NEWS_POOL_INTERVAL (varsayılan 12h) + BORSA_NEWS_BROADCAST_INTERVAL (varsayılan 7m)")
	fmt.Println("   GET  /api/news/recent?limit=25")

	err := http.ListenAndServe(":8080", nil)
	if err != nil {
		log.Fatal("Sunucu başlatılamadı: ", err)
	}
}

func serveFrontend(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" || r.URL.Path == "/index.html" {
		http.ServeFile(w, r, filepath.Join("frontend", "index.html"))
		return
	}
	p := strings.Trim(strings.ToLower(r.URL.Path), "/")
	if p == "" || strings.Contains(p, "/") || strings.Contains(p, ".") {
		http.NotFound(w, r)
		return
	}
	if _, ok := engine.InstrumentBySymbol(p); ok {
		http.ServeFile(w, r, filepath.Join("frontend", "company.html"))
		return
	}
	http.NotFound(w, r)
}
