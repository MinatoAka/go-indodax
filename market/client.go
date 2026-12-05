// Package market mengambil dan membersihkan data pasar publik Indodax
// (candle harian TradingView History, daftar pair, dan jam server).
//
// Package ini tidak membutuhkan API key dan tidak bergantung pada library
// indikator apa pun. Tipe Candle didefinisikan sendiri supaya aplikasi bebas
// memilih library analisis (misalnya chronos-calc) tanpa membuat dependensi
// terbalik.
package market

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MinatoAka/myhttp"
)

// DefaultBaseURL adalah host publik Indodax untuk data pasar.
const DefaultBaseURL = "https://indodax.com"

const (
	historyPath    = "/tradingview/history_v2"
	pairsPath      = "/api/pairs"
	serverTimePath = "/api/server_time"

	// maxBody membatasi response supaya request yang salah tidak menghabiskan
	// memori. Riwayat 5 tahun hanya beberapa ratus KB.
	maxBody = 2 << 20
)

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) " +
	"AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

// Client adalah HTTP client untuk data pasar. Aman dipakai bersamaan.
type Client struct {
	http    *myhttp.Client
	baseURL string
}

type clientConfig struct {
	baseURL string
	http    *myhttp.Client
}

// Option mengatur Client saat dibuat.
type Option func(*clientConfig)

// WithBaseURL mengganti host data pasar. Berguna untuk testing atau proxy.
// Default: DefaultBaseURL.
func WithBaseURL(u string) Option {
	return func(c *clientConfig) {
		if u = strings.TrimSpace(u); u != "" {
			c.baseURL = u
		}
	}
}

// WithHTTPClient memakai myhttp.Client milik pemanggil, misalnya kalau butuh
// retry/rate-limit/DNS yang berbeda dari default.
func WithHTTPClient(h *myhttp.Client) Option {
	return func(c *clientConfig) {
		if h != nil {
			c.http = h
		}
	}
}

// New membuat Client dengan konfigurasi transport default: retry 3x, rate
// limit 5 request/detik, timeout 15 detik, dan DNS-over-HTTPS Cloudflare.
func New(opts ...Option) *Client {
	cfg := &clientConfig{baseURL: DefaultBaseURL}
	for _, opt := range opts {
		opt(cfg)
	}

	if cfg.http == nil {
		cfg.http = myhttp.New(
			myhttp.WithRetry(3, 1*time.Second),
			myhttp.WithRateLimit(5),
			myhttp.WithTimeout(15*time.Second),
			myhttp.WithDNS("https://cloudflare-dns.com/dns-query"),
			myhttp.WithUserAgent(defaultUserAgent),
		)
	}

	return &Client{
		http:    cfg.http,
		baseURL: strings.TrimRight(cfg.baseURL, "/"),
	}
}

// defaultClient dipakai oleh fungsi package-level supaya pemakaian sederhana
// tidak perlu membuat Client sendiri.
var defaultClient = New()

// CloseIdleConnections menutup koneksi idle milik client.
func (c *Client) CloseIdleConnections() {
	c.http.CloseIdleConnections()
}

// get menjalankan GET dan mengembalikan body mentah. Response non-200 diubah
// menjadi error yang menyertakan potongan body (maksimal 100 byte).
func (c *Client) get(ctx context.Context, path string, query url.Values) ([]byte, error) {
	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 100))
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBody {
		return nil, fmt.Errorf("response body melebihi %d byte", maxBody)
	}
	return body, nil
}

// --- Fungsi package-level (memakai client default) ---

// FetchDaily mengambil jumlah hari terakhir candle harian yang sudah tutup.
func FetchDaily(ctx context.Context, pair string, days int) ([]Candle, error) {
	return defaultClient.FetchDaily(ctx, pair, days)
}

// FetchDailyAt sama seperti FetchDaily, tapi memakai `now` sebagai acuan waktu.
func FetchDailyAt(ctx context.Context, pair string, days int, now time.Time) ([]Candle, error) {
	return defaultClient.FetchDailyAt(ctx, pair, days, now)
}

// FetchRange mengambil candle harian antara from dan to.
func FetchRange(ctx context.Context, pair string, from, to time.Time) ([]Candle, error) {
	return defaultClient.FetchRange(ctx, pair, from, to)
}

// FetchRangeAt sama seperti FetchRange, tapi memakai `now` sebagai acuan waktu.
func FetchRangeAt(ctx context.Context, pair string, from, to, now time.Time) ([]Candle, error) {
	return defaultClient.FetchRangeAt(ctx, pair, from, to, now)
}

// Pairs mengambil daftar semua pair Indodax.
func Pairs(ctx context.Context) ([]Pair, error) {
	return defaultClient.Pairs(ctx)
}

// ActiveIDRPairs mengambil pair IDR yang tidak maintenance/suspended.
func ActiveIDRPairs(ctx context.Context) ([]Pair, error) {
	return defaultClient.ActiveIDRPairs(ctx)
}

// ServerTime mengambil jam server Indodax dalam UTC.
func ServerTime(ctx context.Context) (time.Time, error) {
	return defaultClient.ServerTime(ctx)
}

// ServerTimeString mengambil jam server dalam format "2006/01/02 15:04:05 UTC".
func ServerTimeString(ctx context.Context) (string, error) {
	return defaultClient.ServerTimeString(ctx)
}
