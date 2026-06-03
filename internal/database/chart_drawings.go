package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// GetChartDrawings kullanıcı + sembol için kayıtlı KlineCharts overlay JSON dizisi ([]).
func GetChartDrawings(userID int, symbol string) (json.RawMessage, error) {
	if DB == nil {
		return nil, errors.New("veri tabanı bağlı değil")
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	var raw sql.NullString
	err := DB.QueryRow(
		`SELECT overlays::text FROM chart_drawings WHERE user_id = $1 AND symbol = $2`,
		userID, symbol,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return []byte("[]"), nil
	}
	if err != nil {
		return nil, err
	}
	if !raw.Valid || raw.String == "" {
		return []byte("[]"), nil
	}
	return json.RawMessage(raw.String), nil
}

// UpsertChartDrawings overlays'ı JSON dizi olarak saklar (doğrulama API katmanında).
func UpsertChartDrawings(userID int, symbol string, overlaysJSON []byte) error {
	if DB == nil {
		return errors.New("veri tabanı bağlı değil")
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	_, err := DB.Exec(`
		INSERT INTO chart_drawings (user_id, symbol, overlays, updated_at)
		VALUES ($1, $2, $3::jsonb, NOW())
		ON CONFLICT (user_id, symbol) DO UPDATE SET
			overlays = EXCLUDED.overlays,
			updated_at = NOW()`,
		userID, symbol, overlaysJSON,
	)
	return err
}
