package indodax

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/MinatoAka/myhttp"
)

// Client adalah wrapper utama untuk interaksi Indodax API.
// Ia memegang kredensial dan transport instance.
type Client struct {
	apiKey         string
	secretKey      string
	baseURLPrivate string
	baseURLPublic  string
	recvWindow     int64
	http           *myhttp.Client // Reuse myhttp sebagai indirect dependency
}

// Option adalah fungsi modifier untuk konfigurasi Client saat inisialisasi.
type Option func(*clientConfig)

// clientConfig menyimpan opsi internal sebelum dibangun jadi myhttp.Client.
type clientConfig struct {
	retries        int
	retryWait      time.Duration
	rateLimit      int
	timeout        time.Duration
	attemptTimeout time.Duration
	recvWindow     int64
	userAgent      string
	dnsURL         string
	dnsFallback    bool
	baseURLPrivate string
	baseURLPublic  string
	retryPOST      bool
}

// BalanceResult menyimpan saldo akun.
type BalanceResult struct {
	IDR      float64
	Asset    float64
	AssetRaw string
}

// SubmitOrderRequest — Payload untuk Market Order.
type SubmitOrderRequest struct {
	Symbol           string `json:"symbol"`
	Side             string `json:"side"`                       // BUY atau SELL
	QuoteOrderQty    string `json:"quoteOrderQty,omitempty"`    // Wajib untuk BUY (Nominal IDR)
	Quantity         string `json:"quantity,omitempty"`         // Wajib untuk SELL (Jumlah Aset)
	NewClientOrderID string `json:"newClientOrderId,omitempty"` // Optional, untuk idempotency
}

// OrderResult menyimpan SELURUH output detail order dari Indodax API.
// Tipe data string digunakan untuk angka agar presisi tidak hilang saat parsing.
type OrderResult struct {
	Symbol              string      `json:"symbol"`
	OrderID             int64       `json:"orderId"`
	ClientOrderID       string      `json:"clientOrderId,omitempty"`
	Side                string      `json:"side,omitempty"`
	Type                string      `json:"type,omitempty"`
	Price               json.Number `json:"price,omitempty"`
	OrigQty             json.Number `json:"origQty,omitempty"`
	ExecutedQty         json.Number `json:"executedQty,omitempty"`
	CummulativeQuoteQty json.Number `json:"cummulativeQuoteQty,omitempty"`
	FullOrderID         string      `json:"fullOrderId,omitempty"`
}

type PairInfo struct {
	ID     string  `json:"id"`
	MinQty float64 `json:"trade_min_traded_currency"`
}

type TickerResponse struct {
	Symbol string      `json:"symbol"`
	Price  json.Number `json:"price"`
}

// TradeHistoryRequest adalah parameter untuk GET /api/v2/myTrades.
type TradeHistoryRequest struct {
	Symbol        string // Mandatory (e.g., btcidr)
	FullOrderID   string
	ClientOrderID string // Optional
	StartTime     int64  // Optional, Unix milliseconds
	EndTime       int64  // Optional, Unix milliseconds
	Limit         int    // Optional, min 10, max 1000, default 500
	Sort          string // Optional, "asc" atau "desc", default "desc"
}

// Trade merepresentasikan satu baris trade fill dari GET /api/v2/myTrades.
// Menggunakan json.Number untuk menjaga presisi desimal asli dari API.
type Trade struct {
	TradeID         string      `json:"tradeId"`
	OrderID         string      `json:"orderId"`
	ClientOrderID   string      `json:"clientOrderId"`
	Symbol          string      `json:"symbol"`
	Price           json.Number `json:"price"`
	Qty             json.Number `json:"qty"`
	QuoteQty        json.Number `json:"quoteQty"`
	Commission      json.Number `json:"commission"`
	CommissionAsset string      `json:"commissionAsset"`
	IsBuyer         bool        `json:"isBuyer"`
	IsMaker         bool        `json:"isMaker"`
	Time            int64       `json:"time"`
}

// tradeHistoryResponse adalah wrapper response dari endpoint myTrades.
type tradeHistoryResponse struct {
	Data []Trade `json:"data"`
}

// Error report API
type IndodaxError struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

func (e *IndodaxError) Error() string {
	return fmt.Sprintf("indodax api error (code %d): %s", e.Code, e.Msg)
}

func (e *IndodaxError) IsRateLimit() bool           { return e.Code == -1003 }
func (e *IndodaxError) IsInvalidCredentials() bool  { return e.Code == -1002 || e.Code == -2014 }
func (e *IndodaxError) IsInvalidTimestamp() bool    { return e.Code == -1021 }
func (e *IndodaxError) IsInvalidSignature() bool    { return e.Code == -1022 }
func (e *IndodaxError) IsInsufficientBalance() bool { return e.Code == -4026 }
func (e *IndodaxError) IsOrderNotFound() bool       { return e.Code == -2013 || e.Code == 1112 }
func (e *IndodaxError) IsMarketSuspended() bool     { return e.Code == -1016 }
func (e *IndodaxError) IsOrderRejected() bool       { return e.Code == -2010 }
func (e *IndodaxError) IsAccessBlocked() bool       { return e.Code == -2015 }
