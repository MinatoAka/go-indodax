package indodax

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MinatoAka/myhttp"
)

// WithRetry mengatur retry policy.
func WithRetry(retries int, wait time.Duration) Option {
	return func(c *clientConfig) {
		c.retries = retries
		c.retryWait = wait
	}
}

// WithRetryPOST mengizinkan retry untuk request POST (default: false).
// HATI-HATI: untuk endpoint order, retry bisa bikin order dobel kalau server
// sudah menerima request pertama. Pakai NewClientOrderID untuk idempotency.
func WithRetryPOST(enable bool) Option {
	return func(c *clientConfig) {
		c.retryPOST = enable
	}
}

// WithRateLimit mengatur rate limit request per detik.
func WithRateLimit(limit int) Option {
	return func(c *clientConfig) {
		c.rateLimit = limit
	}
}

// WithTimeout mengatur timeout total HTTP client (termasuk semua retry).
func WithTimeout(d time.Duration) Option {
	return func(c *clientConfig) {
		c.timeout = d
	}
}

// WithAttemptTimeout membatasi waktu tunggu response header per attempt.
// Default: 5 detik. Timeout total tetap diatur WithTimeout.
func WithAttemptTimeout(d time.Duration) Option {
	return func(c *clientConfig) {
		c.attemptTimeout = d
	}
}

// WithRecvWindow mengatur masa validitas request signed dalam milidetik.
// Default: otomatis mengikuti WithTimeout (minimal 5000, maksimal 60000),
// supaya retry tidak ditolak dengan error -1021 (invalid timestamp).
func WithRecvWindow(ms int64) Option {
	return func(c *clientConfig) {
		if ms > 0 {
			c.recvWindow = ms
		}
	}
}

// WithUserAgent mengatur custom User-Agent.
func WithUserAgent(ua string) Option {
	return func(c *clientConfig) {
		c.userAgent = ua
	}
}

// WithBaseURLPrivate mengganti base URL TAPI v2.
// Default: https://api.indodax.com
func WithBaseURLPrivate(u string) Option {
	return func(c *clientConfig) {
		if u = strings.TrimSpace(u); u != "" {
			c.baseURLPrivate = u
		}
	}
}

// WithBaseURLPublic mengganti base URL endpoint public legacy (/api/pairs).
// Default: https://indodax.com
func WithBaseURLPublic(u string) Option {
	return func(c *clientConfig) {
		if u = strings.TrimSpace(u); u != "" {
			c.baseURLPublic = u
		}
	}
}

// WithDNS mengatur endpoint DNS-over-HTTPS (DoH).
// String kosong memakai Quad9, sama seperti default myhttp.
// Fallback ke resolver sistem aktif by default; lihat WithDNSFallback.
func WithDNS(dnsURL string) Option {
	return func(c *clientConfig) {
		c.dnsURL = strings.TrimSpace(dnsURL)
	}
}

// WithDNSFallback mengizinkan fallback ke resolver sistem kalau DoH gagal.
// Default: true, supaya request tetap jalan saat Quad9 bermasalah.
// Set false kalau mau strict DoH-only.
func WithDNSFallback(enable bool) Option {
	return func(c *clientConfig) {
		c.dnsFallback = enable
	}
}

// New membuat instance Client baru dengan kredensial dan opsi transport.
// Jika apiKey/secretKey kosong, method Private akan gagal runtime (expected behavior).
func New(apiKey, secretKey string, opts ...Option) (*Client, error) {
	cfg := &clientConfig{
		retries:        3,
		retryWait:      1 * time.Second,
		rateLimit:      5,
		timeout:        15 * time.Second,
		attemptTimeout: 5 * time.Second,
		userAgent:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		dnsURL:         "",
		dnsFallback:    true,
		baseURLPrivate: BaseURLPrivate,
		baseURLPublic:  BaseURLPublic,
		retryPOST:      false,
	}

	for _, opt := range opts {
		opt(cfg)
	}

	cfg.baseURLPrivate = strings.TrimRight(cfg.baseURLPrivate, "/")
	cfg.baseURLPublic = strings.TrimRight(cfg.baseURLPublic, "/")

	recvWindow := cfg.recvWindow
	if recvWindow <= 0 {
		// Request signed bisa di-retry dalam rentang timeout total. Tanpa
		// recvWindow yang cukup lebar, attempt kedua bisa ditolak -1021.
		recvWindow = 5000
		if cfg.retries > 0 && cfg.timeout > 0 {
			recvWindow = cfg.timeout.Milliseconds() + 1000
		}
		if recvWindow < 5000 {
			recvWindow = 5000
		}
		if recvWindow > 60000 {
			recvWindow = 60000
		}
	}

	// Bangun myhttp.Client dengan opsi yang disamakan
	myOpts := []myhttp.Option{
		myhttp.WithRetry(cfg.retries, cfg.retryWait),
		myhttp.WithRateLimit(cfg.rateLimit),
		myhttp.WithTimeout(cfg.timeout),
		myhttp.WithAttemptTimeout(cfg.attemptTimeout),
		myhttp.WithUserAgent(cfg.userAgent),
		myhttp.WithDNS(cfg.dnsURL),
		myhttp.WithDNSFallback(cfg.dnsFallback),
		myhttp.WithRetryPOST(cfg.retryPOST),
	}

	httpClient := myhttp.New(myOpts...)

	if httpClient == nil {
		return nil, fmt.Errorf("gagal inisialisasi myhttp client")
	}

	return &Client{
		apiKey:         apiKey,
		secretKey:      secretKey,
		baseURLPrivate: cfg.baseURLPrivate,
		baseURLPublic:  cfg.baseURLPublic,
		recvWindow:     recvWindow,
		http:           httpClient,
	}, nil
}

// doRequest adalah helper internal untuk mengeksekusi HTTP request via myhttp.
// Ini memastikan semua response body dibatasi (LimitReader) dan closed properly.
func (c *Client) doRequest(ctx context.Context, req *http.Request) ([]byte, error) {
	req = req.WithContext(ctx)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("transport error: %w", err)
	}
	defer resp.Body.Close()

	// Batas 2MB untuk mencegah memory exhaustion (DDoS protection)
	const maxBody = 2 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("read body error: %w", err)
	}
	if len(body) > maxBody {
		return nil, fmt.Errorf("response body exceeds %d bytes", maxBody)
	}

	// Indodax bisa mengirim JSON error dengan status 200 maupun 4xx/5xx.
	// Cek di sini supaya semua endpoint (public & private) konsisten.
	if apiErr := checkAPIError(body); apiErr != nil {
		return nil, apiErr
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Fallback jika server Indodax down atau membalas HTML/teks biasa (bukan JSON error)
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, errorBodySnippet(body))
	}

	return body, nil
}

// errorBodySnippet membatasi isi body yang ikut masuk ke pesan error supaya
// log tidak membengkak saat server membalas HTML/teks besar.
func errorBodySnippet(body []byte) string {
	const limit = 512
	if len(body) <= limit {
		return string(body)
	}
	return strings.ToValidUTF8(string(body[:limit]), "") + "...(truncated)"
}

// --- HELPER MARKET ORDER (Mencegah salah parameter Buy vs Sell) ---
// PlaceMarketBuy melakukan pembelian instan menggunakan nominal IDR (quoteOrderQty).
func (c *Client) PlaceMarketBuy(ctx context.Context, pair string, idrAmount float64) (OrderResult, error) {
	if math.IsNaN(idrAmount) || math.IsInf(idrAmount, 0) || idrAmount <= 0 {
		return OrderResult{}, fmt.Errorf("idrAmount must be a positive number")
	}
	return c.SubmitOrder(ctx, SubmitOrderRequest{
		Symbol:        strings.ToUpper(strings.TrimSpace(pair)),
		Side:          "BUY",
		QuoteOrderQty: strconv.FormatFloat(math.Round(idrAmount), 'f', 0, 64),
	})
}

// PlaceMarketSell melakukan penjualan instan menggunakan jumlah koin (quantity).
func (c *Client) PlaceMarketSell(ctx context.Context, pair string, coinAmountRaw string) (OrderResult, error) {
	return c.SubmitOrder(ctx, SubmitOrderRequest{
		Symbol:   strings.ToUpper(strings.TrimSpace(pair)),
		Side:     "SELL",
		Quantity: strings.TrimSpace(coinAmountRaw),
	})
}

// CloseIdleConnections menutup semua koneksi idle milik client.
func (c *Client) CloseIdleConnections() {
	c.http.CloseIdleConnections()
}
