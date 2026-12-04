package market

import (
	"context"
	"net/http"
	"testing"
)

func TestPairsParsesMixedMinQty(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(pairsPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, []map[string]any{
			{
				"id": "btcidr", "symbol": "BTCIDR", "base_currency": "idr", "traded_currency": "btc",
				"trade_min_traded_currency": 0.0001,
			},
			{
				"id": "ethidr", "symbol": "ETHIDR", "base_currency": "idr", "traded_currency": "eth",
				"trade_min_traded_currency": "0.001", // API kadang mengirim string
			},
			{
				"id": "", "symbol": "KOSONG", "base_currency": "idr",
				"trade_min_traded_currency": 1,
			},
			{
				"id": "usdtidr", "symbol": "USDTIDR", "base_currency": "idr", "traded_currency": "usdt",
				"trade_min_traded_currency": 1, "is_maintenance": 1,
			},
		})
	})

	client := newTestClient(t, mux)
	pairs, err := client.Pairs(context.Background())
	if err != nil {
		t.Fatalf("Pairs: %v", err)
	}
	if len(pairs) != 3 {
		t.Fatalf("len = %d, want 3 (id kosong dibuang): %+v", len(pairs), pairs)
	}
	if pairs[0].MinQty != 0.0001 {
		t.Errorf("MinQty angka = %v, want 0.0001", pairs[0].MinQty)
	}
	if pairs[1].MinQty != 0.001 {
		t.Errorf("MinQty string = %v, want 0.001", pairs[1].MinQty)
	}
	if !pairs[0].IsIDR() {
		t.Error("btcidr harus terdeteksi IDR")
	}
	if !pairs[0].Active() {
		t.Error("btcidr harus aktif")
	}
	if pairs[2].Active() {
		t.Error("usdtidr maintenance tidak boleh aktif")
	}
}

func TestActiveIDRPairs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(pairsPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, []map[string]any{
			{"id": "btcidr", "base_currency": "idr", "trade_min_traded_currency": 0.0001},
			{"id": "ethidr", "base_currency": "idr", "trade_min_traded_currency": 0.001, "is_market_suspended": 1},
			{"id": "btcusdt", "base_currency": "usdt", "trade_min_traded_currency": 0.0001},
		})
	})

	client := newTestClient(t, mux)
	pairs, err := client.ActiveIDRPairs(context.Background())
	if err != nil {
		t.Fatalf("ActiveIDRPairs: %v", err)
	}
	if len(pairs) != 1 || pairs[0].ID != "btcidr" {
		t.Fatalf("ActiveIDRPairs = %+v, want hanya btcidr", pairs)
	}
}
