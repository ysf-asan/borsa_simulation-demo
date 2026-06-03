package models

// Emir türleri sabitleri
const (
	Buy  = "AL"
	Sell = "SAT"
)

// Order (Emir) yapısı
type Order struct {
	ID       string
	Type     string
	Price    float64
	Quantity int
}

// Company (Şirket) yapısı
type Company struct {
	ID           int
	Symbol       string
	Name         string
	TotalShares  int
	CurrentPrice float64
}

// User (Kullanıcı) yapısı
type User struct {
	ID       int
	Username string
	Balance  float64
}
