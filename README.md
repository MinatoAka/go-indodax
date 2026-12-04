# go-indodax

[![Go Reference](https://pkg.go.dev/badge/github.com/MinatoAka/go-indodax.svg)](https://pkg.go.dev/github.com/MinatoAka/go-indodax)
[![Go](https://github.com/MinatoAka/go-indodax/actions/workflows/go.yml/badge.svg)](https://github.com/MinatoAka/go-indodax/actions/workflows/go.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

Toolkit Go untuk Indodax: Trade API v2, signing request, dan data pasar publik.
Hanya memakai standard library Go plus [`myhttp`](https://github.com/MinatoAka/myhttp) untuk transport.

Repo ini menggabungkan tiga kebutuhan yang sebelumnya tersebar di `indodax-go`,
`hmacgo`, dan salinan `api/ohcl.go` di tiap proyek.

## Status

`v0.1.x` — API masih bisa berubah sebelum `v1.0.0`. Perilaku candle harian
sengaja dibuat identik dengan bot (`BotIndodax`) supaya sinyal tidak bergeser.

## Install

```bash
go get github.com/MinatoAka/go-indodax@latest
```

Butuh Go 1.26 atau lebih baru.

## Struktur package

| Package | Import | Isi |
|---|---|---|
| `indodax` | `github.com/MinatoAka/go-indodax` | Trade API v2: market order, saldo, trade history, ticker, pairs |
| `auth` | `github.com/MinatoAka/go-indodax/auth` | `SignSHA256` / `SignSHA512`, `BuildQuery`, `Verify*` |
| `market` | `github.com/MinatoAka/go-indodax/market` | Candle harian, daftar pair publik, jam server |

`market` **tidak** bergantung pada `chronos-calc` atau library indikator lain.
Tipe `market.Candle` punya field yang sama dengan `chronoscalc.Candle`, jadi
konversinya cukup satu loop.

## Trade API

```go
client, err := indodax.New(apiKey, secretKey)
if err != nil {
    return err
}
defer client.CloseIdleConnections()

balances, err := client.Balances(ctx, "btcidr")
order, err := client.PlaceMarketBuy(ctx, "btcidr", 100_000)
order, err = client.PlaceMarketSell(ctx, "btcidr", "0.00030391")
```

Angka uang memakai `json.Number`/string mentah. Untuk SELL, jangan konversi
`AssetRaw` ke `float64` — presisi bisa berubah dan ditolak API (`-1111`).

## Signing

```go
payload := auth.BuildQuery(map[string]string{
    "symbol": "btcidr",
    "side":   "buy",
})
sig := auth.SignSHA256(payload, secret)
```

`BuildQuery` mengurutkan key, URL-encode value, dan melewati value kosong.
Urutan argumen signing adalah `(payload, secret)`, sama seperti `hmacgo` v1.

## Market data

```go
ctx := context.Background()

// 365 candle harian terakhir yang sudah tutup.
candles, err := market.FetchDaily(ctx, "btcidr", 365)

// Rentang tertentu (dibulatkan ke awal hari UTC).
candles, err = market.FetchRange(ctx, "btcidr",
    time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
    time.Now().UTC(),
)

pairs, err := market.ActiveIDRPairs(ctx)
serverTime, err := market.ServerTimeString(ctx)
```

Butuh transport khusus (retry, DNS, timeout):

```go
mc := market.New(
    market.WithBaseURL("https://indodax.com"),
    // atau market.WithHTTPClient(myhttp.New(...))
)
candles, err := mc.FetchDaily(ctx, "btcidr", 365)
```

### Jaminan kualitas candle

Sama dengan aturan bot, bukan versi longgar:

- Hanya candle yang **sudah tutup**; candle hari berjalan dibuang.
- Timestamp detik maupun milidetik dinormalisasi ke UTC.
- OHLC harus positif dan konsisten (`high >= max(open, close)`, `low <= min(open, close)`).
- Volume `0` diterima; volume negatif/NaN/Inf ditolak.
- Hasil diurutkan naik dan bebas duplikat (baris terakhir menang).
- Outlier dibersihkan: body di luar band 2x (atau 5x di ujung data) dibuang,
  wick ekstrem dipotong ke band.
- Tidak ada candle valid → error, bukan slice kosong.

## Konversi ke chronos-calc

```go
func toChronos(in []market.Candle) []chronoscalc.Candle {
    out := make([]chronoscalc.Candle, len(in))
    for i, c := range in {
        out[i] = chronoscalc.Candle{
            Date: c.Date, Pair: c.Pair,
            Open: c.Open, High: c.High, Low: c.Low,
            Close: c.Close, Volume: c.Volume,
        }
    }
    return out
}
```

Strategi seperti `CheckEMABullish`, TP/SL, dan backtest sengaja **tidak** masuk
ke library. Itu tetap di aplikasi atau `chronos-calc`.

## Migrasi dari repo lama

| Lama | Baru |
|---|---|
| `hmacgo.SignSHA256` | `auth.SignSHA256` |
| `hmacgo.BuildQuery` | `auth.BuildQuery` |
| `api.FetchOHLC(pair, days)` | `market.FetchDaily(ctx, pair, days)` |
| `api.FetchOHLC(pair, from, to)` | `market.FetchRange(ctx, pair, from, to)` |
| `api.FetchPairs()` | `market.Pairs(ctx)` / `market.ActiveIDRPairs(ctx)` |
| `api.LiveServerTime()` | `market.ServerTimeString(ctx)` |
| `[]chronoscalc.Candle` | `[]market.Candle` + konversi di atas |

## Test

```bash
gofmt -l .
go vet ./...
go test -race -count=1 ./...
```

Semua test offline (httptest), tidak butuh API key maupun jaringan.

## Lisensi

MIT — lihat [LICENSE](LICENSE).
