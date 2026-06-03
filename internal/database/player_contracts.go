package database

import (
	"database/sql"
	"errors"
	"time"
)

type PlayerContract struct {
	ID             int64     `json:"id"`
	UserID         int       `json:"user_id"`
	Symbol         string    `json:"symbol"`
	ContractType   string    `json:"contract_type"`
	StrikePrice    float64   `json:"strike_price"`
	ContractsOwned int       `json:"contracts_owned"`
	AverageCost    float64   `json:"average_cost"`
	ExpiresAt      time.Time `json:"expires_at"`
	OpenedAt       time.Time `json:"opened_at"` // sıfır = eski kayıt (NULL)
}

func ensurePlayerContractsTable() {
	if DB == nil {
		return
	}
	_, err := DB.Exec(`
CREATE TABLE IF NOT EXISTS player_contracts (
	id SERIAL PRIMARY KEY,
	user_id INT REFERENCES users(id),
	symbol VARCHAR(10) NOT NULL,
	contract_type VARCHAR(4) NOT NULL,
	strike_price NUMERIC(10, 2) NOT NULL,
	contracts_owned INT NOT NULL,
	average_cost NUMERIC(10, 2) NOT NULL,
	expires_at TIMESTAMP NOT NULL
)`)
	if err != nil {
		panic("player_contracts tablosu oluşturulamadı: " + err.Error())
	}
	_, _ = DB.Exec(`ALTER TABLE player_contracts ADD COLUMN IF NOT EXISTS opened_at TIMESTAMPTZ`)
}

func InsertPlayerContract(c PlayerContract) error {
	if DB == nil {
		return errors.New("veri tabanı bağlı değil")
	}
	opened := c.OpenedAt
	if opened.IsZero() {
		opened = time.Now().UTC()
	}
	_, err := DB.Exec(`
INSERT INTO player_contracts (user_id, symbol, contract_type, strike_price, contracts_owned, average_cost, expires_at, opened_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		c.UserID, c.Symbol, c.ContractType, c.StrikePrice, c.ContractsOwned, c.AverageCost, c.ExpiresAt, opened,
	)
	return err
}

func GetPlayerContractByID(contractID int64) (*PlayerContract, error) {
	if DB == nil {
		return nil, errors.New("veri tabanı bağlı değil")
	}
	var c PlayerContract
	var openedAt sql.NullTime
	err := DB.QueryRow(`
SELECT id, user_id, symbol, contract_type, strike_price::float8, contracts_owned, average_cost::float8, expires_at, opened_at
FROM player_contracts WHERE id = $1`, contractID).
		Scan(&c.ID, &c.UserID, &c.Symbol, &c.ContractType, &c.StrikePrice, &c.ContractsOwned, &c.AverageCost, &c.ExpiresAt, &openedAt)
	if err != nil {
		return nil, err
	}
	if openedAt.Valid {
		c.OpenedAt = openedAt.Time.UTC()
	}
	return &c, nil
}

func DeletePlayerContract(contractID int64) error {
	if DB == nil {
		return errors.New("veri tabanı bağlı değil")
	}
	_, err := DB.Exec(`DELETE FROM player_contracts WHERE id = $1`, contractID)
	return err
}

func UpdatePlayerContractQuantity(contractID int64, contractsOwned int) error {
	if DB == nil {
		return errors.New("veri tabanı bağlı değil")
	}
	_, err := DB.Exec(`UPDATE player_contracts SET contracts_owned = $2 WHERE id = $1`, contractID, contractsOwned)
	return err
}

func ListPlayerContractsByUser(userID int) ([]PlayerContract, error) {
	if DB == nil {
		return nil, errors.New("veri tabanı bağlı değil")
	}
	rows, err := DB.Query(`
SELECT id, user_id, symbol, contract_type, strike_price::float8, contracts_owned, average_cost::float8, expires_at, opened_at
FROM player_contracts
WHERE user_id = $1 AND contracts_owned > 0
ORDER BY expires_at ASC, symbol ASC, strike_price ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]PlayerContract, 0, 8)
	for rows.Next() {
		var c PlayerContract
		var openedAt sql.NullTime
		if err := rows.Scan(&c.ID, &c.UserID, &c.Symbol, &c.ContractType, &c.StrikePrice, &c.ContractsOwned, &c.AverageCost, &c.ExpiresAt, &openedAt); err != nil {
			return nil, err
		}
		if openedAt.Valid {
			c.OpenedAt = openedAt.Time.UTC()
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
