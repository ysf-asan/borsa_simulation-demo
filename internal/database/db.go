package database

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"strings"

	_ "github.com/lib/pq"
)

// Global DB değişkeni (Diğer paketlerden erişebilmek için)
var DB *sql.DB

// ConnectDB, AWS RDS / PostgreSQL'e bağlanır. dbName örn. postgres veya portfolio.
func ConnectDB(host, user, password, dbName string) {
	if strings.TrimSpace(dbName) == "" {
		dbName = "postgres"
	}
	hostPort := host
	if !strings.Contains(host, ":") {
		hostPort = net.JoinHostPort(host, "5432")
	}
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   hostPort,
		Path:   "/" + dbName,
	}
	q := url.Values{}
	q.Set("sslmode", "require")
	u.RawQuery = q.Encode()
	connStr := u.String()

	var err error
	DB, err = sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal("Sürücü hatası: ", err)
	}

	err = DB.Ping()
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "28P01") || strings.Contains(msg, "password authentication failed") {
			log.Fatal(
				"PostgreSQL şifre/kullanıcı hatası (28P01).\n",
				"  → borsa.env içinde BORSA_DB_USER ve BORSA_DB_PASS RDS ile aynı mı kontrol edin.\n",
				"  → Şifrede boşluk veya özel karakter varsa çift tırnak kullanın: BORSA_DB_PASS=\"...\"\n",
				"  → AWS RDS: master şifresini unuttuysanız konsoldan Modify → şifre sıfırlayın.\n",
				"Teknik detay: ", err,
			)
		}
		log.Fatal("Veri tabanına ulaşılamıyor: ", err)
	}

	fmt.Println("✅ Veri tabanına başarıyla bağlanıldı.")
}

// SetupTables, oyun için gerekli temel tabloları inşa eder
func SetupTables() {
	_, err := DB.Exec(`
	CREATE TABLE IF NOT EXISTS companies (
		id SERIAL PRIMARY KEY,
		symbol VARCHAR(10) UNIQUE NOT NULL,
		name VARCHAR(100) NOT NULL,
		total_shares INT NOT NULL,
		current_price NUMERIC(10, 2) NOT NULL
	);`)
	if err != nil {
		log.Fatal("❌ companies tablosu oluşturulamadı: ", err)
	}
	ensureCompanyProfileColumns()
	ensureCompanyFundamentalsTable()
	ensureCompanyFundamentalsHistoryTable()
	ensureNewsTables()
	ensureTradeOrdersTables()
	ensurePlayerContractsTable()
	_, err = DB.Exec(`
	CREATE TABLE IF NOT EXISTS users (
		id SERIAL PRIMARY KEY,
		username VARCHAR(50) UNIQUE NOT NULL,
		balance NUMERIC(15, 2) NOT NULL
	);`)
	if err != nil {
		log.Fatal("❌ users tablosu oluşturulamadı: ", err)
	}
	_, err = DB.Exec(`
	CREATE TABLE IF NOT EXISTS portfolios (
		user_id INT REFERENCES users(id),
		symbol VARCHAR(10) NOT NULL,
		shares INT DEFAULT 0,
		average_price NUMERIC(10, 2) DEFAULT 0,
		PRIMARY KEY (user_id, symbol)
	);`)
	if err != nil {
		log.Fatal("❌ portfolios tablosu oluşturulamadı: ", err)
	}
	_, err = DB.Exec(`
	CREATE TABLE IF NOT EXISTS trades_tick (
		time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		symbol VARCHAR(10) NOT NULL,
		price NUMERIC(10, 2) NOT NULL,
		volume INT NOT NULL
	);`)
	if err != nil {
		log.Fatal("❌ trades_tick tablosu oluşturulamadı: ", err)
	}
	_, err = DB.Exec(`CREATE INDEX IF NOT EXISTS trades_tick_symbol_time_desc ON trades_tick (symbol, time DESC)`)
	if err != nil {
		log.Fatal("❌ trades_tick indeksi oluşturulamadı: ", err)
	}
	_, err = DB.Exec(`
	CREATE TABLE IF NOT EXISTS chart_drawings (
		user_id INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		symbol VARCHAR(10) NOT NULL,
		overlays JSONB NOT NULL DEFAULT '[]',
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		PRIMARY KEY (user_id, symbol)
	);`)
	if err != nil {
		log.Fatal("❌ chart_drawings tablosu oluşturulamadı: ", err)
	}
	_, err = DB.Exec(`CREATE INDEX IF NOT EXISTS chart_drawings_user ON chart_drawings (user_id)`)
	if err != nil {
		log.Fatal("❌ chart_drawings indeksi oluşturulamadı: ", err)
	}
	_, err = DB.Exec(`
	CREATE TABLE IF NOT EXISTS real_market_history (
		time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		symbol VARCHAR(12) NOT NULL,
		price NUMERIC(15, 6) NOT NULL
	);`)
	if err != nil {
		log.Fatal("❌ real_market_history tablosu oluşturulamadı: ", err)
	}
	_, err = DB.Exec(`CREATE INDEX IF NOT EXISTS real_market_history_symbol_time_desc ON real_market_history (symbol, time DESC)`)
	if err != nil {
		log.Fatal("❌ real_market_history indeksi oluşturulamadı: ", err)
	}
	_, err = DB.Exec(`
		INSERT INTO users (id, username, balance) VALUES (1, 'Oyuncu_01', 50000.00)
		ON CONFLICT (id) DO NOTHING`)
	if err != nil {
		log.Fatal("❌ test kullanıcı eklenemedi: ", err)
	}
	SeedDefaultCompanies()
	RunPctReferenceMaintenance()
	DetectTimescaleExtension()
	fmt.Println("✅ Veri tabanı tabloları hazır.")
}

func ensureCompanyProfileColumns() {
	_, _ = DB.Exec(`ALTER TABLE companies ALTER COLUMN name TYPE VARCHAR(200)`)
	alters := []string{
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS sector VARCHAR(160) NOT NULL DEFAULT ''`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS tagline VARCHAR(280) NOT NULL DEFAULT ''`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS ceo_name VARCHAR(160) NOT NULL DEFAULT ''`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS headquarters VARCHAR(200) NOT NULL DEFAULT ''`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS major_shareholders TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS financial_snapshot TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS analyst_outlook TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS leadership_board TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS pct_ref_price NUMERIC(15, 4)`,
		`ALTER TABLE companies ADD COLUMN IF NOT EXISTS pct_ref_date DATE`,
	}
	for _, q := range alters {
		if _, err := DB.Exec(q); err != nil {
			log.Fatal("❌ companies profil kolonları: ", err)
		}
	}
}

// GetUserBalance kullanıcının bakiyesini getirir
func GetUserBalance(userID int) float64 {
	if DB == nil {
		return 0
	}
	var balance float64
	err := DB.QueryRow("SELECT balance FROM users WHERE id = $1", userID).Scan(&balance)
	if err != nil {
		return 0
	}
	return balance
}

// GetUserShares kullanıcının elindeki hisse adedini getirir
func GetUserShares(userID int, symbol string) int {
	if DB == nil {
		return 0
	}
	var shares int
	err := DB.QueryRow(
		"SELECT shares FROM portfolios WHERE user_id = $1 AND symbol = $2",
		userID, symbol,
	).Scan(&shares)
	if err != nil {
		return 0
	}
	return shares
}

// UpdateAfterTrade işlem sonrası users + portfolios tablolarını tek transaction içinde günceller.
func UpdateAfterTrade(userID int, symbol string, action string, qty int, totalCost float64) (newBal float64, newShares int, newAvgPrice float64, err error) {
	if DB == nil || qty <= 0 {
		return GetUserBalance(userID), GetUserShares(userID, symbol), 0, nil
	}

	tx, err := DB.Begin()
	if err != nil {
		return 0, 0, 0, fmt.Errorf("tx başlatılamadı: %w", err)
	}
	defer tx.Rollback()

	switch action {
	case "AL":
		res, err := tx.Exec(
			"UPDATE users SET balance = balance - $1 WHERE id = $2",
			totalCost, userID,
		)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("bakiye düşürme: %w", err)
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return 0, 0, 0, fmt.Errorf("kullanıcı id=%d bulunamadı veya bakiye güncellenemedi", userID)
		}
		// $3 yalnızca INT olarak kullanılmalı; ::numeric karışınca pq 42P08 üretir.
		if _, err := tx.Exec(`
			INSERT INTO portfolios (user_id, symbol, shares, average_price)
			VALUES ($1, $2, $3, ($4::numeric / NULLIF($3, 0)::numeric))
			ON CONFLICT (user_id, symbol)
			DO UPDATE SET
				average_price = ((portfolios.shares::numeric * portfolios.average_price) + $4::numeric) / (portfolios.shares + $3)::numeric,
				shares = portfolios.shares + $3
		`, userID, symbol, qty, totalCost); err != nil {
			return 0, 0, 0, fmt.Errorf("portföy (alım): %w", err)
		}
	case "SAT":
		if _, err := tx.Exec(
			"UPDATE users SET balance = balance + $1 WHERE id = $2",
			totalCost, userID,
		); err != nil {
			return 0, 0, 0, fmt.Errorf("bakiye artırma: %w", err)
		}
		if _, err := tx.Exec(
			"UPDATE portfolios SET shares = shares - $1 WHERE user_id = $2 AND symbol = $3",
			qty, userID, symbol,
		); err != nil {
			return 0, 0, 0, fmt.Errorf("portföy (satım lot): %w", err)
		}
		if _, err := tx.Exec(
			"DELETE FROM portfolios WHERE user_id = $1 AND symbol = $2 AND shares <= 0",
			userID, symbol,
		); err != nil {
			return 0, 0, 0, fmt.Errorf("portföy (satım temizlik): %w", err)
		}
	default:
		return 0, 0, 0, fmt.Errorf("bilinmeyen işlem: %s", action)
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, 0, fmt.Errorf("commit: %w", err)
	}

	if err := DB.QueryRow("SELECT balance FROM users WHERE id = $1", userID).Scan(&newBal); err != nil {
		return 0, 0, 0, fmt.Errorf("bakiye okuma: %w", err)
	}
	pErr := DB.QueryRow(
		"SELECT shares, average_price FROM portfolios WHERE user_id = $1 AND symbol = $2",
		userID, symbol,
	).Scan(&newShares, &newAvgPrice)
	if pErr != nil {
		if !errors.Is(pErr, sql.ErrNoRows) {
			return newBal, 0, 0, fmt.Errorf("portföy okuma: %w", pErr)
		}
		newShares, newAvgPrice = 0, 0
	}

	log.Printf("💾 DB güncellendi | user=%d %s %s | lot=%d tutar=%.2f | bakiye=%.2f portföy_lot=%d ort_maliyet=%.2f",
		userID, symbol, action, qty, totalCost, newBal, newShares, newAvgPrice)
	return newBal, newShares, newAvgPrice, nil
}
