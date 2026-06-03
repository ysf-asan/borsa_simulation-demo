package database

import (
	"database/sql"
	"errors"
)

// PortfolioPosition kullanıcı + sembol bazlı satır (companies ile güncel fiyat)
type PortfolioPosition struct {
	Symbol        string  `json:"symbol"`
	Shares        int     `json:"shares"`
	AveragePrice  float64 `json:"average_price"`
	CurrentPrice  float64 `json:"current_price"`
	MarketValue   float64 `json:"market_value"`
}

// PortfolioSummary kullanıcı portföyü + nakit + toplam varlık
type PortfolioSummary struct {
	UserID           int                 `json:"user_id"`
	Balance          float64             `json:"balance"`
	Positions        []PortfolioPosition `json:"positions"`
	TotalMarketValue float64             `json:"total_market_value"`
	TotalAssets      float64             `json:"total_assets"`
}

// GetPortfolioByUserID portfolios + companies join; sadece shares > 0
func GetPortfolioByUserID(userID int) (*PortfolioSummary, error) {
	if DB == nil {
		return nil, errors.New("veri tabanı bağlı değil")
	}

	var bal float64
	err := DB.QueryRow(`SELECT balance FROM users WHERE id = $1`, userID).Scan(&bal)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &PortfolioSummary{UserID: userID, Positions: []PortfolioPosition{}}, nil
		}
		return nil, err
	}

	rows, err := DB.Query(`
		SELECT p.symbol, p.shares, p.average_price::float8,
			COALESCE(c.current_price, p.average_price)::float8 AS ref_price
		FROM portfolios p
		LEFT JOIN companies c ON c.symbol = p.symbol
		WHERE p.user_id = $1 AND p.shares > 0
		ORDER BY p.symbol`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var positions []PortfolioPosition
	var totalMV float64
	for rows.Next() {
		var p PortfolioPosition
		var ref float64
		if err := rows.Scan(&p.Symbol, &p.Shares, &p.AveragePrice, &ref); err != nil {
			return nil, err
		}
		p.CurrentPrice = ref
		p.MarketValue = float64(p.Shares) * ref
		totalMV += p.MarketValue
		positions = append(positions, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if positions == nil {
		positions = []PortfolioPosition{}
	}

	return &PortfolioSummary{
		UserID:           userID,
		Balance:          bal,
		Positions:        positions,
		TotalMarketValue: totalMV,
		TotalAssets:      bal + totalMV,
	}, nil
}
