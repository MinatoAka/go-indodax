package market

import (
	"math"
	"testing"
	"time"
)

func testCandle(date string, o, h, l, c, v float64) Candle {
	return Candle{
		Date: date, Pair: "testidr",
		Open: o, High: h, Low: l, Close: c, Volume: v,
	}
}

func testRaw(ts float64, o, h, l, c, v float64) rawCandle {
	return rawCandle{Time: ts, Open: o, High: h, Low: l, Close: c, Volume: v}
}

func TestToCandleRejectsPartialCandle(t *testing.T) {
	now := time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC).Unix()
	today := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC).Unix()
	yesterday := today - 86400

	r := testRaw(float64(today), 100, 110, 90, 105, 10)
	if _, ok := toCandle("bnbidr", r, now); ok {
		t.Fatal("candle hari berjalan (belum tutup) harus ditolak")
	}

	r = testRaw(float64(yesterday), 100, 110, 90, 105, 10)
	c, ok := toCandle("bnbidr", r, now)
	if !ok {
		t.Fatal("candle kemarin yang sudah tutup harus diterima")
	}
	if c.Date != "2026-12-02" {
		t.Fatalf("Date = %q, want 2026-12-02", c.Date)
	}
}

func TestToCandleHandlesMillisecondTimestamp(t *testing.T) {
	now := time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC).Unix()
	yesterday := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC).Unix()

	r := testRaw(float64(yesterday*1000), 100, 110, 90, 105, 10)
	c, ok := toCandle("bnbidr", r, now)
	if !ok {
		t.Fatal("timestamp milidetik harus dinormalisasi, bukan ditolak")
	}
	if c.Date != "2026-12-02" {
		t.Fatalf("Date = %q, want 2026-12-02", c.Date)
	}
}

func TestToCandleRejectsInvalidOHLC(t *testing.T) {
	now := time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC).Unix()
	ts := float64(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC).Unix())

	cases := []struct {
		name string
		r    rawCandle
	}{
		{"high di bawah close", testRaw(ts, 100, 104, 90, 105, 1)},
		{"low di atas open", testRaw(ts, 100, 110, 101, 105, 1)},
		{"open nol", testRaw(ts, 0, 110, 90, 105, 1)},
		{"volume negatif", testRaw(ts, 100, 110, 90, 105, -1)},
		{"timestamp nol", testRaw(0, 100, 110, 90, 105, 1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := toCandle("bnbidr", tc.r, now); ok {
				t.Fatal("candle tidak valid seharusnya ditolak")
			}
		})
	}
}

func TestToCandleAllowsZeroVolume(t *testing.T) {
	now := time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC).Unix()
	ts := float64(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC).Unix())

	r := testRaw(ts, 100, 110, 90, 105, 0)
	if _, ok := toCandle("bnbidr", r, now); !ok {
		t.Fatal("volume 0 (hari tanpa transaksi) harus tetap diterima")
	}
}

func TestNormalizeCandlesSortsAndDedupes(t *testing.T) {
	in := []Candle{
		testCandle("2026-01-03", 3, 3, 3, 3, 1),
		testCandle("2026-01-01", 1, 1, 1, 1, 1),
		testCandle("2026-01-02", 2, 2, 2, 2, 1),
		testCandle("2026-01-02", 20, 20, 20, 20, 1), // duplikat: harus menang
	}

	out := normalizeCandles(in)
	if len(out) != 3 {
		t.Fatalf("len = %d, want 3", len(out))
	}
	for i, want := range []string{"2026-01-01", "2026-01-02", "2026-01-03"} {
		if out[i].Date != want {
			t.Fatalf("out[%d].Date = %q, want %q", i, out[i].Date, want)
		}
	}
	if out[1].Close != 20 {
		t.Fatalf("duplikat harus memakai baris terakhir, Close = %v", out[1].Close)
	}
}

func TestSanitizeCandlesDropsBrokenBody(t *testing.T) {
	in := []Candle{
		testCandle("2022-09-03", 25_000_000, 25_500_000, 24_800_000, 25_200_000, 1),
		testCandle("2022-09-04", 25_200_000, 25_600_000, 25_000_000, 25_400_000, 1),
		testCandle("2022-09-05", 1, 25_556_999, 1, 25_556_999, 1), // body rusak
		testCandle("2022-09-06", 25_400_000, 25_700_000, 25_300_000, 25_500_000, 1),
	}

	out := sanitizeCandles(in)
	if len(out) != 3 {
		t.Fatalf("len = %d, want 3", len(out))
	}
	for _, c := range out {
		if c.Date == "2022-09-05" {
			t.Fatal("candle dengan open/low = 1 masih lolos")
		}
	}
}

func TestSanitizeCandlesClampsHugeWick(t *testing.T) {
	in := []Candle{
		testCandle("2024-12-11", 44_000_000, 44_500_000, 43_500_000, 44_100_000, 1),
		testCandle("2024-12-12", 44_100_000, 44_300_000, 43_800_000, 44_000_000, 1),
		testCandle("2024-12-13", 44_000_000, 1_000_000_000, 41_800_000, 41_883_000, 1),
		testCandle("2024-12-14", 41_883_000, 42_200_000, 41_500_000, 42_000_000, 1),
	}

	out := sanitizeCandles(in)
	if len(out) != len(in) {
		t.Fatalf("len = %d, want %d; body wajar jangan dibuang", len(out), len(in))
	}
	for _, c := range out {
		if c.Date != "2024-12-13" {
			continue
		}
		if c.High >= 1_000_000_000 {
			t.Fatalf("High tidak dipotong: %v", c.High)
		}
		if c.High < math.Max(c.Open, c.Close) {
			t.Fatalf("High (%v) < body (%v)", c.High, math.Max(c.Open, c.Close))
		}
	}
}

func TestSanitizeCandlesKeepsRealBigMove(t *testing.T) {
	in := []Candle{
		testCandle("2026-01-01", 100, 110, 95, 100, 1),
		testCandle("2026-01-02", 100, 180, 100, 175, 1),
		testCandle("2026-01-03", 175, 200, 170, 195, 1),
		testCandle("2026-01-04", 195, 210, 190, 205, 1),
	}

	out := sanitizeCandles(in)
	if len(out) != len(in) {
		t.Fatalf("len = %d, want %d; pergerakan asli jangan dibuang", len(out), len(in))
	}
	for i := range in {
		if out[i] != in[i] {
			t.Fatalf("candle %d berubah: got %+v, want %+v", i, out[i], in[i])
		}
	}
}
