package market

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// FetchDaily mengambil candle harian dari endpoint TradingView History Indodax
// untuk `days` hari terakhir.
//
// Hanya candle yang sudah tutup yang dikembalikan. Candle hari berjalan masih
// bergerak, jadi kalau ikut dihitung, hasil analisis bisa berubah-ubah dalam
// satu hari. Hasil selalu terurut naik
// berdasarkan tanggal, bebas duplikat, dan sudah dibersihkan dari outlier.
//
// Fungsi ini SILENT (tidak ada log/print), hanya return data atau error.
func (c *Client) FetchDaily(ctx context.Context, pair string, days int) ([]Candle, error) {
	return c.FetchDailyAt(ctx, pair, days, time.Now().UTC())
}

// FetchDailyAt sama seperti FetchDaily, tapi memakai `now` sebagai acuan waktu
// untuk menentukan batas hari dan membuang candle yang belum tutup. Berguna
// kalau aplikasi memakai jam server, bukan jam perangkat.
//
// `now` wajib diisi dan akan dinormalisasi ke UTC.
func (c *Client) FetchDailyAt(ctx context.Context, pair string, days int, now time.Time) ([]Candle, error) {
	if days <= 0 {
		return nil, fmt.Errorf("days harus > 0, didapat: %d", days)
	}
	if now.IsZero() {
		return nil, errors.New("now wajib diisi")
	}

	now = now.UTC()
	// Bulatkan ke awal hari agar rentang konsisten dan candle hari ini
	// (yang belum tutup) bisa dikenali lalu dibuang.
	to := now.Truncate(24 * time.Hour)
	from := to.AddDate(0, 0, -days)

	return c.fetch(ctx, pair, from, to, now)
}

// FetchRange mengambil candle harian antara from dan to.
//
// from dan to dibulatkan ke awal hari UTC. Candle pada hari `to` tidak ikut
// karena belum tentu sudah tutup; sama seperti FetchDaily, hasilnya selalu
// terurut, bebas duplikat, dan sudah disanitasi.
func (c *Client) FetchRange(ctx context.Context, pair string, from, to time.Time) ([]Candle, error) {
	return c.FetchRangeAt(ctx, pair, from, to, time.Now().UTC())
}

// FetchRangeAt sama seperti FetchRange, tapi memakai `now` sebagai acuan waktu
// untuk membatasi rentang dan membuang candle yang belum tutup.
//
// `now` wajib diisi dan akan dinormalisasi ke UTC.
func (c *Client) FetchRangeAt(ctx context.Context, pair string, from, to, now time.Time) ([]Candle, error) {
	if from.IsZero() || to.IsZero() {
		return nil, errors.New("from dan to wajib diisi")
	}
	if now.IsZero() {
		return nil, errors.New("now wajib diisi")
	}

	now = now.UTC()
	today := now.Truncate(24 * time.Hour)

	from = from.UTC().Truncate(24 * time.Hour)
	to = to.UTC().Truncate(24 * time.Hour)
	if to.After(today) {
		to = today
	}
	if !to.After(from) {
		return nil, fmt.Errorf("from (%s) harus sebelum to (%s)", from.Format(dateLayout), to.Format(dateLayout))
	}

	return c.fetch(ctx, pair, from, to, now)
}

// fetch adalah inti pengambilan data: validasi parameter, request, parsing,
// lalu normalisasi dan sanitasi dengan aturan yang sama seperti FetchDaily.
func (c *Client) fetch(ctx context.Context, pair string, from, to, now time.Time) ([]Candle, error) {
	pair = strings.ToLower(strings.TrimSpace(pair))
	if pair == "" {
		return nil, errors.New("pair tidak boleh kosong")
	}

	query := url.Values{}
	query.Set("symbol", pair)
	query.Set("tf", "1D")
	query.Set("from", strconv.FormatInt(from.Unix(), 10))
	query.Set("to", strconv.FormatInt(to.Unix(), 10))

	body, err := c.get(ctx, historyPath, query)
	if err != nil {
		return nil, err
	}

	var rawCandles []rawCandle
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&rawCandles); err != nil {
		return nil, fmt.Errorf("parse candle JSON: %w", err)
	}

	nowUnix := now.Unix()
	candles := make([]Candle, 0, len(rawCandles))
	for _, r := range rawCandles {
		if candle, ok := toCandle(pair, r, nowUnix); ok {
			candles = append(candles, candle)
		}
	}

	candles = normalizeCandles(candles)
	candles = sanitizeCandles(candles)
	if len(candles) == 0 {
		return nil, fmt.Errorf("tidak ada candle valid untuk %s", strings.ToUpper(pair))
	}
	return candles, nil
}
