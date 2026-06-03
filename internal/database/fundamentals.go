package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

// CompanyFundamentals AI üretimli bilanço / istatistik satırı (company_fundamentals).
type CompanyFundamentals struct {
	Symbol              string    `json:"symbol"`
	Currency            string    `json:"currency"`
	FiscalPeriodLabel   string    `json:"fiscal_period_label"`
	MarketCap           float64   `json:"market_cap"`
	EnterpriseValue     float64   `json:"enterprise_value,omitempty"`
	TotalRevenueTTM     float64   `json:"total_revenue_ttm"`
	NetIncomeTTM        float64   `json:"net_income_ttm"`
	EBITDATTM           float64   `json:"ebitda_ttm,omitempty"`
	TotalDebt           float64   `json:"total_debt"`
	CashAndEquivalents  float64   `json:"cash_and_equivalents"`
	TotalAssets         float64   `json:"total_assets"`
	TotalEquity         float64   `json:"total_equity"`
	Employees           int       `json:"employees,omitempty"`
	GrossMarginPct      float64   `json:"gross_margin_pct,omitempty"`
	NetMarginPct        float64   `json:"net_margin_pct,omitempty"`
	DebtToEquity        float64   `json:"debt_to_equity,omitempty"`
	CurrentRatio        float64   `json:"current_ratio,omitempty"`
	AISummary           string    `json:"ai_summary"`
	SourceModel         string    `json:"source_model,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
}

func ensureCompanyFundamentalsTable() {
	if DB == nil {
		return
	}
	_, err := DB.Exec(`
CREATE TABLE IF NOT EXISTS company_fundamentals (
	symbol VARCHAR(10) PRIMARY KEY REFERENCES companies(symbol) ON UPDATE CASCADE ON DELETE CASCADE,
	currency VARCHAR(3) NOT NULL DEFAULT 'USD',
	fiscal_period_label VARCHAR(64) NOT NULL DEFAULT '',
	market_cap NUMERIC(22, 2) NOT NULL,
	enterprise_value NUMERIC(22, 2),
	total_revenue_ttm NUMERIC(22, 2) NOT NULL,
	net_income_ttm NUMERIC(22, 2) NOT NULL,
	ebitda_ttm NUMERIC(22, 2),
	total_debt NUMERIC(22, 2) NOT NULL,
	cash_and_equivalents NUMERIC(22, 2) NOT NULL,
	total_assets NUMERIC(22, 2) NOT NULL,
	total_equity NUMERIC(22, 2) NOT NULL,
	employees INT,
	gross_margin_pct NUMERIC(12, 6),
	net_margin_pct NUMERIC(12, 6),
	debt_to_equity NUMERIC(16, 6),
	current_ratio NUMERIC(14, 6),
	ai_summary TEXT NOT NULL DEFAULT '',
	source_model VARCHAR(80) NOT NULL DEFAULT '',
	raw_json JSONB,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);`)
	if err != nil {
		log.Fatal("❌ company_fundamentals tablosu: ", err)
	}
}

// aiFundamentalsJSON yalnızca model çıktısı ayrıştırma için (symbol DB tarafında eklenir).
type aiFundamentalsJSON struct {
	Currency           string  `json:"currency"`
	FiscalPeriodLabel  string  `json:"fiscal_period_label"`
	MarketCap          float64 `json:"market_cap"`
	EnterpriseValue    float64 `json:"enterprise_value"`
	TotalRevenueTTM    float64 `json:"total_revenue_ttm"`
	NetIncomeTTM       float64 `json:"net_income_ttm"`
	EBITDATTM          float64 `json:"ebitda_ttm"`
	TotalDebt          float64 `json:"total_debt"`
	CashAndEquivalents float64 `json:"cash_and_equivalents"`
	TotalAssets        float64 `json:"total_assets"`
	TotalEquity        float64 `json:"total_equity"`
	Employees          int     `json:"employees"`
	GrossMarginPct     float64 `json:"gross_margin_pct"`
	NetMarginPct       float64 `json:"net_margin_pct"`
	DebtToEquity       float64 `json:"debt_to_equity"`
	CurrentRatio       float64 `json:"current_ratio"`
	AISummary          string  `json:"ai_summary"`
}

// UpsertFundamentalsFromAIJSON ham model JSON'unu doğrular, piyasa değerini fiyat×ihraç ile hizalar, kaydeder.
func UpsertFundamentalsFromAIJSON(symbol string, totalShares int, currentPrice float64, sourceModel string, raw []byte) (*CompanyFundamentals, error) {
	if DB == nil {
		return nil, errors.New("veri tabanı bağlı değil")
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	var payload aiFundamentalsJSON
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("json: %w", err)
	}
	if strings.TrimSpace(payload.Currency) == "" {
		payload.Currency = "USD"
	}
	marketCap := float64(totalShares) * currentPrice
	if marketCap <= 0 && payload.MarketCap > 0 {
		marketCap = payload.MarketCap
	}
	now := time.Now().UTC()
	ev := sql.NullFloat64{}
	if payload.EnterpriseValue != 0 {
		ev = sql.NullFloat64{Float64: payload.EnterpriseValue, Valid: true}
	}
	ebitda := sql.NullFloat64{}
	if payload.EBITDATTM != 0 {
		ebitda = sql.NullFloat64{Float64: payload.EBITDATTM, Valid: true}
	}
	emp := sql.NullInt32{}
	if payload.Employees > 0 {
		emp = sql.NullInt32{Int32: int32(payload.Employees), Valid: true}
	}
	gm := sqlNullFloat(payload.GrossMarginPct)
	nm := sqlNullFloat(payload.NetMarginPct)
	de := sqlNullFloat(payload.DebtToEquity)
	cr := sqlNullFloat(payload.CurrentRatio)

	_, err := DB.Exec(`
INSERT INTO company_fundamentals (
	symbol, currency, fiscal_period_label, market_cap, enterprise_value,
	total_revenue_ttm, net_income_ttm, ebitda_ttm, total_debt, cash_and_equivalents,
	total_assets, total_equity, employees, gross_margin_pct, net_margin_pct,
	debt_to_equity, current_ratio, ai_summary, source_model, raw_json, updated_at
) VALUES (
	$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21
)
ON CONFLICT (symbol) DO UPDATE SET
	currency = EXCLUDED.currency,
	fiscal_period_label = EXCLUDED.fiscal_period_label,
	market_cap = EXCLUDED.market_cap,
	enterprise_value = EXCLUDED.enterprise_value,
	total_revenue_ttm = EXCLUDED.total_revenue_ttm,
	net_income_ttm = EXCLUDED.net_income_ttm,
	ebitda_ttm = EXCLUDED.ebitda_ttm,
	total_debt = EXCLUDED.total_debt,
	cash_and_equivalents = EXCLUDED.cash_and_equivalents,
	total_assets = EXCLUDED.total_assets,
	total_equity = EXCLUDED.total_equity,
	employees = EXCLUDED.employees,
	gross_margin_pct = EXCLUDED.gross_margin_pct,
	net_margin_pct = EXCLUDED.net_margin_pct,
	debt_to_equity = EXCLUDED.debt_to_equity,
	current_ratio = EXCLUDED.current_ratio,
	ai_summary = EXCLUDED.ai_summary,
	source_model = EXCLUDED.source_model,
	raw_json = EXCLUDED.raw_json,
	updated_at = EXCLUDED.updated_at`,
		symbol, payload.Currency, payload.FiscalPeriodLabel, marketCap, ev,
		payload.TotalRevenueTTM, payload.NetIncomeTTM, ebitda, payload.TotalDebt, payload.CashAndEquivalents,
		payload.TotalAssets, payload.TotalEquity, emp, gm, nm, de, cr,
		payload.AISummary, sourceModel, raw, now,
	)
	if err != nil {
		return nil, err
	}
	f, err := GetFundamentalsBySymbol(symbol)
	if err != nil {
		return nil, err
	}
	if f != nil {
		LogFundamentalsSnapshot(symbol, sourceModel, raw, f)
	}
	return f, nil
}

func sqlNullFloat(v float64) sql.NullFloat64 {
	if v == 0 {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: v, Valid: true}
}

// GetFundamentalsBySymbol yoksa nil, hata yok.
func GetFundamentalsBySymbol(symbol string) (*CompanyFundamentals, error) {
	if DB == nil {
		return nil, nil
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	var f CompanyFundamentals
	var ev, ebitda, gm, nm, de, cr sql.NullFloat64
	var emp sql.NullInt32
	err := DB.QueryRow(`
SELECT symbol, currency, fiscal_period_label,
	market_cap::float8, enterprise_value::float8,
	total_revenue_ttm::float8, net_income_ttm::float8, ebitda_ttm::float8,
	total_debt::float8, cash_and_equivalents::float8, total_assets::float8, total_equity::float8,
	employees, gross_margin_pct::float8, net_margin_pct::float8, debt_to_equity::float8, current_ratio::float8,
	ai_summary, COALESCE(source_model,''), updated_at
FROM company_fundamentals WHERE symbol = $1`, symbol,
	).Scan(
		&f.Symbol, &f.Currency, &f.FiscalPeriodLabel,
		&f.MarketCap, &ev,
		&f.TotalRevenueTTM, &f.NetIncomeTTM, &ebitda,
		&f.TotalDebt, &f.CashAndEquivalents, &f.TotalAssets, &f.TotalEquity,
		&emp, &gm, &nm, &de, &cr,
		&f.AISummary, &f.SourceModel, &f.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if ev.Valid {
		f.EnterpriseValue = ev.Float64
	}
	if ebitda.Valid {
		f.EBITDATTM = ebitda.Float64
	}
	if emp.Valid {
		f.Employees = int(emp.Int32)
	}
	if gm.Valid {
		f.GrossMarginPct = gm.Float64
	}
	if nm.Valid {
		f.NetMarginPct = nm.Float64
	}
	if de.Valid {
		f.DebtToEquity = de.Float64
	}
	if cr.Valid {
		f.CurrentRatio = cr.Float64
	}
	return &f, nil
}
