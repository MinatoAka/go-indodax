package market

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"time"
)

const (
	dateLayout          = "2006-01-02"
	candleWindowSeconds = int64(24 * 60 * 60)
	millisThreshold     = int64(1e11) // timestamp di atas ini dianggap milidetik
)

// Candle adalah satu candle harian yang sudah tervalidasi dan dibersihkan.
//
// Field dan JSON tag-nya sengaja sama dengan chronoscalc.Candle supaya aplikasi
// bisa mengonversi bolak-balik tanpa mengubah logika indikator.
type Candle struct {
	Date   string  `json:"date"`
	Pair   string  `json:"pair"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume float64 `json:"volume"`
}

// rawCandle adalah bentuk mentah satu baris respons TradingView History.
// Nilainya interface{} karena Indodax kadang mengirim angka dan kadang string.
type rawCandle struct {
	Time   interface{} `json:"Time"`
	Open   interface{} `json:"Open"`
	High   interface{} `json:"High"`
	Low    interface{} `json:"Low"`
	Close  interface{} `json:"Close"`
	Volume interface{} `json:"Volume"`
}

// toCandle memvalidasi satu baris API dan mengubahnya menjadi Candle.
//
// Baris ditolak kalau timestamp tidak valid, OHLC tidak positif, volume negatif,
// relasi OHLC tidak konsisten, atau candle-nya belum tutup.
func toCandle(pair string, r rawCandle, now int64) (Candle, bool) {
	o := toFloat64(r.Open)
	h := toFloat64(r.High)
	l := toFloat64(r.Low)
	c := toFloat64(r.Close)
	v := toFloat64(r.Volume)
	t := toFloat64(r.Time)

	if !isFinitePositive(o) || !isFinitePositive(h) ||
		!isFinitePositive(l) || !isFinitePositive(c) {
		return Candle{}, false
	}
	// Volume 0 sah untuk pair tipis; yang tidak boleh negatif/NaN/Inf.
	if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return Candle{}, false
	}
	if t <= 0 || math.IsNaN(t) || math.IsInf(t, 0) {
		return Candle{}, false
	}

	ts := int64(t)
	if ts > millisThreshold {
		ts /= 1000
	}
	if ts <= 0 {
		return Candle{}, false
	}

	if h < l || h < math.Max(o, c) || l > math.Min(o, c) {
		return Candle{}, false
	}
	// Candle yang window 24 jamnya belum lewat masih berjalan (partial).
	if ts+candleWindowSeconds > now {
		return Candle{}, false
	}

	return Candle{
		Date:   time.Unix(ts, 0).UTC().Format(dateLayout),
		Pair:   pair,
		Open:   o,
		High:   h,
		Low:    l,
		Close:  c,
		Volume: v,
	}, true
}

// normalizeCandles mengurutkan candle naik berdasarkan tanggal dan membuang
// duplikat. Untuk tanggal yang sama, data terakhir di slice dianggap paling baru.
func normalizeCandles(candles []Candle) []Candle {
	if len(candles) < 2 {
		return candles
	}

	sorted := make([]Candle, len(candles))
	copy(sorted, candles)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })

	out := sorted[:0]
	for _, c := range sorted {
		if len(out) > 0 && out[len(out)-1].Date == c.Date {
			out[len(out)-1] = c // duplikat: pakai baris terakhir
			continue
		}
		out = append(out, c)
	}
	return out
}

// sanitizeCandles membersihkan candle yang harganya mustahil dibanding tetangganya.
//
// Endpoint Indodax sesekali mengembalikan baris rusak, misalnya Open/Low = 1
// saat harga asli puluhan juta, atau High = 1 miliar saat harga 44 juta. Satu
// Close palsu saja bisa membalik sinyal EMA, jadi data dibersihkan dengan
// aturan yang sama seperti bot:
//
//   - Kalau Open/Close keluar dari band wajar, candle dibuang.
//   - Kalau hanya High/Low yang ekstrem, candle tetap dipakai tapi wick-nya
//     dipotong ke batas band.
//
// Kalau kedua tetangga tersedia, band-nya 2x dari close terdekat/terjauh.
// Untuk candle di ujung data (hanya punya satu tetangga), band-nya 5x supaya
// pergerakan besar terakhir yang asli tidak ikut dibuang.
func sanitizeCandles(candles []Candle) []Candle {
	if len(candles) < 2 {
		return candles
	}

	out := make([]Candle, 0, len(candles))
	for i, c := range candles {
		hasPrev := i > 0
		hasNext := i < len(candles)-1

		var prev, next float64
		if hasPrev {
			prev = candles[i-1].Close
		}
		if hasNext {
			next = candles[i+1].Close
		}

		var lo, hi, factor float64
		switch {
		case hasPrev && hasNext:
			lo = math.Min(prev, next)
			hi = math.Max(prev, next)
			factor = 2
		case hasPrev:
			lo, hi, factor = prev, prev, 5
		case hasNext:
			lo, hi, factor = next, next, 5
		default:
			out = append(out, c)
			continue
		}

		if lo <= 0 || hi <= 0 {
			continue
		}
		minAllowed := lo / factor
		maxAllowed := hi * factor

		// Body (Open/Close) menentukan harga yang dipakai indikator. Kalau
		// salah satu kelihatan mustahil, seluruh candle tidak layak dipakai.
		if c.Open < minAllowed || c.Open > maxAllowed ||
			c.Close < minAllowed || c.Close > maxAllowed {
			continue
		}

		// Wick boleh lebih ekstrem, tapi kalau melewati band tetangga itu
		// lebih mungkin bad tick daripada harga yang bisa ditradingkan.
		if c.High > maxAllowed {
			c.High = maxAllowed
		}
		if c.High < math.Max(c.Open, c.Close) {
			c.High = math.Max(c.Open, c.Close)
		}
		if c.Low < minAllowed {
			c.Low = minAllowed
		}
		if c.Low > math.Min(c.Open, c.Close) {
			c.Low = math.Min(c.Open, c.Close)
		}

		out = append(out, c)
	}
	return out
}

// toFloat64 mengonversi berbagai tipe data JSON ke float64.
func toFloat64(val interface{}) float64 {
	switch v := val.(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	case json.Number:
		f, _ := v.Float64()
		return f
	default:
		return 0
	}
}

func isFinite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

func isFinitePositive(f float64) bool {
	return isFinite(f) && f > 0
}
