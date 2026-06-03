package database

import (
	"log"
)

// SymbolPriceRef günlük % değişim için DB’deki son fiyat ve referans (gün başı / önceki kapanış mantığı).
type SymbolPriceRef struct {
	Current float64
	Ref     float64
}

// RunPctReferenceMaintenance NULL ref doldurur; takvim günü değiştiyse referansı güncel fiyata çeker.
func RunPctReferenceMaintenance() {
	if DB == nil {
		return
	}
	if _, err := DB.Exec(`
		UPDATE companies
		SET pct_ref_price = current_price, pct_ref_date = CURRENT_DATE
		WHERE pct_ref_price IS NULL`); err != nil {
		log.Printf("pct_ref backfill: %v", err)
	}
	if _, err := DB.Exec(`
		UPDATE companies
		SET pct_ref_price = current_price, pct_ref_date = CURRENT_DATE
		WHERE pct_ref_date IS NULL OR pct_ref_date < CURRENT_DATE`); err != nil {
		log.Printf("pct_ref gün değişimi: %v", err)
	}
}

// CompanyPriceRefs sembol -> son fiyat + günlük referans (yoksa current=ref=0).
func CompanyPriceRefs() (map[string]SymbolPriceRef, error) {
	if DB == nil {
		return nil, nil
	}
	rows, err := DB.Query(`
		SELECT symbol,
			current_price::float8,
			COALESCE(pct_ref_price, current_price)::float8
		FROM companies`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	m := make(map[string]SymbolPriceRef)
	for rows.Next() {
		var sym string
		var cur, ref float64
		if err := rows.Scan(&sym, &cur, &ref); err != nil {
			return nil, err
		}
		m[sym] = SymbolPriceRef{Current: cur, Ref: ref}
	}
	return m, rows.Err()
}
