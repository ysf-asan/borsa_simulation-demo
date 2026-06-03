package database

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"

	"borsa-oyunu/internal/engine"
)

// Company liste ve detay API için tam satır.
type Company struct {
	ID                  int     `json:"id"`
	Symbol              string  `json:"symbol"`
	Name                string  `json:"name"`
	TotalShares         int     `json:"total_shares"`
	CurrentPrice        float64 `json:"current_price"`
	Sector              string  `json:"sector"`
	Tagline             string  `json:"tagline"`
	Description         string  `json:"description"`
	CEOName             string  `json:"ceo_name"`
	Headquarters        string  `json:"headquarters"`
	MajorShareholders   string  `json:"major_shareholders"`
	FinancialSnapshot   string  `json:"financial_snapshot"`
	AnalystOutlook      string  `json:"analyst_outlook"`
	LeadershipBoard     string  `json:"leadership_board"`
}

// SeedDefaultCompanies motor kataloğu + zengin profil metinleri (fiyat: mevcut satır korunur).
func SeedDefaultCompanies() {
	if DB == nil {
		return
	}
	for _, ins := range engine.AllInstruments() {
		narr, ok := companyNarratives[ins.Symbol]
		if !ok {
			log.Printf("SeedDefaultCompanies: narrative yok: %s", ins.Symbol)
			continue
		}
		_, err := DB.Exec(`
			INSERT INTO companies (
				symbol, name, total_shares, current_price,
				sector, tagline, description, ceo_name, headquarters,
				major_shareholders, financial_snapshot, analyst_outlook, leadership_board,
				pct_ref_price, pct_ref_date
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,CURRENT_DATE)
			ON CONFLICT (symbol) DO UPDATE SET
				name = EXCLUDED.name,
				total_shares = EXCLUDED.total_shares,
				sector = EXCLUDED.sector,
				tagline = EXCLUDED.tagline,
				description = EXCLUDED.description,
				ceo_name = EXCLUDED.ceo_name,
				headquarters = EXCLUDED.headquarters,
				major_shareholders = EXCLUDED.major_shareholders,
				financial_snapshot = EXCLUDED.financial_snapshot,
				analyst_outlook = EXCLUDED.analyst_outlook,
				leadership_board = EXCLUDED.leadership_board,
				current_price = companies.current_price,
				pct_ref_price = COALESCE(companies.pct_ref_price, EXCLUDED.pct_ref_price),
				pct_ref_date = COALESCE(companies.pct_ref_date, EXCLUDED.pct_ref_date)`,
			ins.Symbol, ins.Name, ins.TotalShares, ins.InitialPrice,
			narr.Sector, narr.Tagline, narr.Description, narr.CEOName, narr.Headquarters,
			narr.MajorShareholders, narr.FinancialSnapshot, narr.AnalystOutlook, narr.LeadershipBoard,
			ins.InitialPrice,
		)
		if err != nil {
			log.Printf("SeedDefaultCompanies %s: %v", ins.Symbol, err)
			return
		}
	}
	fmt.Printf("✅ companies: %d sembol profili güncellendi.\n", len(engine.AllInstruments()))
}

// UpsertCompany yalın alanlar (admin API).
func UpsertCompany(symbol, name string, totalShares int, currentPrice float64) error {
	if DB == nil {
		return errors.New("veri tabanı bağlı değil")
	}
	_, err := DB.Exec(`
		INSERT INTO companies (symbol, name, total_shares, current_price)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (symbol) DO UPDATE SET
			name = EXCLUDED.name,
			total_shares = EXCLUDED.total_shares,
			current_price = EXCLUDED.current_price`,
		symbol, name, totalShares, currentPrice)
	return err
}

func UpdateCompanyCurrentPrice(symbol string, price float64) error {
	if DB == nil {
		return nil
	}
	_, err := DB.Exec(
		`UPDATE companies SET current_price = $1 WHERE symbol = $2`,
		price, symbol,
	)
	return err
}

func GetCompanyCurrentPrice(symbol string) (price float64, ok bool, err error) {
	if DB == nil {
		return 0, false, nil
	}
	var p float64
	e := DB.QueryRow(
		`SELECT current_price FROM companies WHERE symbol = $1`,
		symbol,
	).Scan(&p)
	if errors.Is(e, sql.ErrNoRows) {
		return 0, false, nil
	}
	if e != nil {
		return 0, false, e
	}
	return p, true, nil
}

// GetCompanyBySymbol tam profil; sembol büyük harf.
func GetCompanyBySymbol(symbol string) (*Company, error) {
	if DB == nil {
		return nil, errors.New("veri tabanı bağlı değil")
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	var c Company
	err := DB.QueryRow(`
		SELECT id, symbol, name, total_shares, current_price::float8,
			COALESCE(sector,''), COALESCE(tagline,''), COALESCE(description,''),
			COALESCE(ceo_name,''), COALESCE(headquarters,''),
			COALESCE(major_shareholders,''), COALESCE(financial_snapshot,''),
			COALESCE(analyst_outlook,''), COALESCE(leadership_board,'')
		FROM companies WHERE symbol = $1`, symbol,
	).Scan(
		&c.ID, &c.Symbol, &c.Name, &c.TotalShares, &c.CurrentPrice,
		&c.Sector, &c.Tagline, &c.Description, &c.CEOName, &c.Headquarters,
		&c.MajorShareholders, &c.FinancialSnapshot, &c.AnalystOutlook, &c.LeadershipBoard,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func ListCompanies() ([]Company, error) {
	if DB == nil {
		return nil, errors.New("veri tabanı bağlı değil")
	}
	rows, err := DB.Query(`
		SELECT id, symbol, name, total_shares, current_price::float8,
			COALESCE(sector,''), COALESCE(tagline,''), COALESCE(description,''),
			COALESCE(ceo_name,''), COALESCE(headquarters,''),
			COALESCE(major_shareholders,''), COALESCE(financial_snapshot,''),
			COALESCE(analyst_outlook,''), COALESCE(leadership_board,'')
		FROM companies ORDER BY symbol`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Company
	for rows.Next() {
		var c Company
		if err := rows.Scan(
			&c.ID, &c.Symbol, &c.Name, &c.TotalShares, &c.CurrentPrice,
			&c.Sector, &c.Tagline, &c.Description, &c.CEOName, &c.Headquarters,
			&c.MajorShareholders, &c.FinancialSnapshot, &c.AnalystOutlook, &c.LeadershipBoard,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CompanyDetailResponse DB varsa canlı fiyatlı kayıt; yoksa motor + kurgu metin (paper).
func CompanyDetailResponse(symbol string) (map[string]interface{}, error) {
	symbol = engine.NormalizeSymbol(symbol)
	ins, ok := engine.InstrumentBySymbol(symbol)
	if !ok {
		return nil, fmt.Errorf("bilinmeyen sembol")
	}
	if DB != nil {
		c, err := GetCompanyBySymbol(symbol)
		if err != nil {
			return nil, err
		}
		if c != nil {
			m := MergeInstrumentMeta(c)
			if f, ferr := GetFundamentalsBySymbol(symbol); ferr == nil && f != nil {
				m["fundamentals"] = f
			}
			return m, nil
		}
	}
	narr, ok := companyNarratives[symbol]
	if !ok {
		return nil, fmt.Errorf("profil tanımı eksik")
	}
	c := Company{
		Symbol:            symbol,
		Name:              ins.Name,
		TotalShares:       ins.TotalShares,
		CurrentPrice:      ins.InitialPrice,
		Sector:            narr.Sector,
		Tagline:           narr.Tagline,
		Description:       narr.Description,
		CEOName:           narr.CEOName,
		Headquarters:      narr.Headquarters,
		MajorShareholders: narr.MajorShareholders,
		FinancialSnapshot: narr.FinancialSnapshot,
		AnalystOutlook:    narr.AnalystOutlook,
		LeadershipBoard:   narr.LeadershipBoard,
	}
	return MergeInstrumentMeta(&c), nil
}

// MergeInstrumentMeta motor volatilite sınıfını API cevabına ekler.
func MergeInstrumentMeta(c *Company) map[string]interface{} {
	if c == nil {
		return nil
	}
	m := map[string]interface{}{
		"id":                    c.ID,
		"symbol":                c.Symbol,
		"name":                  c.Name,
		"total_shares":          c.TotalShares,
		"current_price":         c.CurrentPrice,
		"sector":                c.Sector,
		"tagline":               c.Tagline,
		"description":           c.Description,
		"ceo_name":              c.CEOName,
		"headquarters":          c.Headquarters,
		"major_shareholders":    c.MajorShareholders,
		"financial_snapshot":    c.FinancialSnapshot,
		"analyst_outlook":       c.AnalystOutlook,
		"leadership_board":      c.LeadershipBoard,
		"volatility_class":      "",
		"volatility_note":       "",
		"market_cap_hint":       fmt.Sprintf("%.0f", float64(c.TotalShares)*c.CurrentPrice),
	}
	if ins, ok := engine.InstrumentBySymbol(c.Symbol); ok {
		m["volatility_class"] = ins.VolatilityClass
		m["volatility_note"] = ins.VolatilityNote
	}
	return m
}
