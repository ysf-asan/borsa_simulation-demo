package engine

import (
	"testing"

	"borsa-oyunu/internal/models"
)

func TestRegisterBook(t *testing.T) {
	ob := RegisterBook("TEST", 100.0)
	if ob == nil {
		t.Fatal("expected non-nil order book")
	}
	if ob.Symbol != "TEST" {
		t.Fatalf("expected TEST, got %s", ob.Symbol)
	}
	if ob.LastPrice != 100.0 {
		t.Fatalf("expected 100.0, got %f", ob.LastPrice)
	}
}

func TestBookLookup(t *testing.T) {
	RegisterBook("LOOKUP", 50.0)
	ob, ok := Book("LOOKUP")
	if !ok {
		t.Fatal("expected book to be found")
	}
	if ob == nil {
		t.Fatal("expected non-nil book")
	}
	_, ok = Book("NONEXISTENT")
	if ok {
		t.Fatal("expected book to not be found")
	}
}

func TestAddBuyOrder(t *testing.T) {
	ob := RegisterBook("TEST_BID", 100.0)
	ob.AddOrder(models.Order{ID: "b1", Type: models.Buy, Price: 99.0, Quantity: 10})
	if len(ob.Bids) != 1 {
		t.Fatalf("expected 1 bid, got %d", len(ob.Bids))
	}
	if ob.Bids[0].Price != 99.0 {
		t.Fatalf("expected bid price 99.0, got %f", ob.Bids[0].Price)
	}
}

func TestAddSellOrder(t *testing.T) {
	ob := RegisterBook("TEST_ASK", 100.0)
	ob.AddOrder(models.Order{ID: "s1", Type: models.Sell, Price: 101.0, Quantity: 10})
	if len(ob.Asks) != 1 {
		t.Fatalf("expected 1 ask, got %d", len(ob.Asks))
	}
	if ob.Asks[0].Price != 101.0 {
		t.Fatalf("expected ask price 101.0, got %f", ob.Asks[0].Price)
	}
}

func TestOrderMatching(t *testing.T) {
	ob := RegisterBook("MATCH", 100.0)
	ob.AddOrder(models.Order{ID: "s1", Type: models.Sell, Price: 99.0, Quantity: 5})
	ob.AddOrder(models.Order{ID: "b1", Type: models.Buy, Price: 100.0, Quantity: 5})
	// Orders should match: bid at 100 >= ask at 99
	if ob.LastPrice != 99.0 {
		t.Fatalf("expected last price 99.0 after match, got %f", ob.LastPrice)
	}
	if len(ob.Bids) != 0 {
		t.Fatalf("expected 0 bids after match, got %d", len(ob.Bids))
	}
	if len(ob.Asks) != 0 {
		t.Fatalf("expected 0 asks after match, got %d", len(ob.Asks))
	}
}

func TestPartialOrderMatching(t *testing.T) {
	ob := RegisterBook("PARTIAL", 100.0)
	ob.AddOrder(models.Order{ID: "s1", Type: models.Sell, Price: 98.0, Quantity: 3})
	ob.AddOrder(models.Order{ID: "b1", Type: models.Buy, Price: 100.0, Quantity: 5})
	if ob.LastPrice != 98.0 {
		t.Fatalf("expected last price 98.0, got %f", ob.LastPrice)
	}
	if len(ob.Bids) != 1 {
		t.Fatalf("expected 1 bid remaining, got %d", len(ob.Bids))
	}
	if ob.Bids[0].Quantity != 2 {
		t.Fatalf("expected 2 remaining bid qty, got %d", ob.Bids[0].Quantity)
	}
	if len(ob.Asks) != 0 {
		t.Fatalf("expected 0 asks, got %d", len(ob.Asks))
	}
}

func TestProcessMarketOrderBuy(t *testing.T) {
	ob := RegisterBook("MKT_BUY", 100.0)
	ob.AddOrder(models.Order{ID: "s1", Type: models.Sell, Price: 101.0, Quantity: 10})
	ob.AddOrder(models.Order{ID: "s2", Type: models.Sell, Price: 102.0, Quantity: 10})
	totalCost, execQty := ob.ProcessMarketOrder("AL", 15)
	if execQty != 15 {
		t.Fatalf("expected 15 executed, got %d", execQty)
	}
	expectedCost := 10*101.0 + 5*102.0
	if totalCost != expectedCost {
		t.Fatalf("expected cost %.2f, got %.2f", expectedCost, totalCost)
	}
}

func TestProcessMarketOrderSell(t *testing.T) {
	ob := RegisterBook("MKT_SELL", 100.0)
	ob.AddOrder(models.Order{ID: "b1", Type: models.Buy, Price: 99.0, Quantity: 10})
	ob.AddOrder(models.Order{ID: "b2", Type: models.Buy, Price: 98.0, Quantity: 10})
	totalCost, execQty := ob.ProcessMarketOrder("SAT", 15)
	if execQty != 15 {
		t.Fatalf("expected 15 executed, got %d", execQty)
	}
	expectedCost := 10*99.0 + 5*98.0
	if totalCost != expectedCost {
		t.Fatalf("expected cost %.2f, got %.2f", expectedCost, totalCost)
	}
}

func TestProcessMarketOrderInsufficientLiquidity(t *testing.T) {
	ob := RegisterBook("NO_LIQ", 100.0)
	ob.AddOrder(models.Order{ID: "s1", Type: models.Sell, Price: 101.0, Quantity: 3})
	_, execQty := ob.ProcessMarketOrder("AL", 10)
	if execQty != 0 {
		t.Fatalf("expected 0 executed (insufficient liquidity), got %d", execQty)
	}
}

func TestSnapshotPrices(t *testing.T) {
	RegisterBook("SNAP1", 150.0)
	RegisterBook("SNAP2", 200.0)
	snap := SnapshotPrices()
	if snap["SNAP1"] != 150.0 {
		t.Fatalf("expected SNAP1=150.0, got %f", snap["SNAP1"])
	}
	if snap["SNAP2"] != 200.0 {
		t.Fatalf("expected SNAP2=200.0, got %f", snap["SNAP2"])
	}
}

func TestDepthSnapshot(t *testing.T) {
	ob := RegisterBook("DEPTH", 100.0)
	ob.AddOrder(models.Order{ID: "b1", Type: models.Buy, Price: 99.0, Quantity: 10})
	ob.AddOrder(models.Order{ID: "b2", Type: models.Buy, Price: 98.0, Quantity: 20})
	ob.AddOrder(models.Order{ID: "s1", Type: models.Sell, Price: 101.0, Quantity: 15})
	last, bids, asks, ok := DepthSnapshot("DEPTH", 5)
	if !ok {
		t.Fatal("expected depth snapshot ok")
	}
	if last != 100.0 {
		t.Fatalf("expected last 100.0, got %f", last)
	}
	if len(bids) != 2 {
		t.Fatalf("expected 2 bid levels, got %d", len(bids))
	}
	if len(asks) != 1 {
		t.Fatalf("expected 1 ask level, got %d", len(asks))
	}
}

func TestDepthSnapshotNotFound(t *testing.T) {
	_, _, _, ok := DepthSnapshot("NONEXISTENT", 5)
	if ok {
		t.Fatal("expected ok=false for nonexistent symbol")
	}
}
