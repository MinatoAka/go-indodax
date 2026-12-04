package market

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Pair adalah satu baris dari endpoint /api/pairs Indodax.
//
// ID dan BaseCurrency dibiarkan apa adanya (huruf kecil dari API) supaya kode
// yang sudah membandingkan langsung dengan "idr" tidak perlu berubah.
type Pair struct {
	ID                string `json:"id"`
	Symbol            string `json:"symbol"`
	BaseCurrency      string `json:"base_currency"`
	TradedCurrency    string `json:"traded_currency"`
	Description       string `json:"description"`
	IsMaintenance     int    `json:"is_maintenance"`
	IsMarketSuspended int    `json:"is_market_suspended"`
	// MinQty adalah trade_min_traded_currency yang sudah dikonversi ke float64.
	// Bernilai 0 kalau API tidak mengirim angka yang valid.
	MinQty float64 `json:"min_qty,omitempty"`
}

// Active menandakan pair bisa dipakai (tidak maintenance / suspended).
func (p Pair) Active() bool {
	return p.IsMaintenance == 0 && p.IsMarketSuspended == 0
}

// IsIDR menandakan pair di-quote dengan IDR.
func (p Pair) IsIDR() bool {
	return strings.EqualFold(p.BaseCurrency, "idr")
}

// rawPair memakai json.Number karena trade_min_traded_currency kadang dikirim
// sebagai string dan kadang sebagai angka.
type rawPair struct {
	ID                string      `json:"id"`
	Symbol            string      `json:"symbol"`
	BaseCurrency      string      `json:"base_currency"`
	TradedCurrency    string      `json:"traded_currency"`
	Description       string      `json:"description"`
	IsMaintenance     int         `json:"is_maintenance"`
	IsMarketSuspended int         `json:"is_market_suspended"`
	MinQty            json.Number `json:"trade_min_traded_currency"`
}

// Pairs mengambil daftar semua pair beserta aturan minimum quantity.
func (c *Client) Pairs(ctx context.Context) ([]Pair, error) {
	body, err := c.get(ctx, pairsPath, nil)
	if err != nil {
		return nil, fmt.Errorf("pairs fetch failed: %w", err)
	}

	var raw []rawPair
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("parse pairs JSON: %w", err)
	}

	pairs := make([]Pair, 0, len(raw))
	for _, p := range raw {
		if strings.TrimSpace(p.ID) == "" {
			continue
		}
		minQty, errConv := p.MinQty.Float64()
		if errConv != nil || minQty < 0 {
			minQty = 0
		}
		pairs = append(pairs, Pair{
			ID:                p.ID,
			Symbol:            p.Symbol,
			BaseCurrency:      p.BaseCurrency,
			TradedCurrency:    p.TradedCurrency,
			Description:       p.Description,
			IsMaintenance:     p.IsMaintenance,
			IsMarketSuspended: p.IsMarketSuspended,
			MinQty:            minQty,
		})
	}
	return pairs, nil
}

// ActiveIDRPairs mengambil pair IDR yang tidak sedang maintenance/suspended.
func (c *Client) ActiveIDRPairs(ctx context.Context) ([]Pair, error) {
	pairs, err := c.Pairs(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]Pair, 0, len(pairs))
	for _, p := range pairs {
		if p.IsIDR() && p.Active() {
			out = append(out, p)
		}
	}
	return out, nil
}
