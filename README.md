# go-indodax

[![Go Reference](https://pkg.go.dev/badge/github.com/MinatoAka/go-indodax.svg)](https://pkg.go.dev/github.com/MinatoAka/go-indodax)
[![Go](https://github.com/MinatoAka/go-indodax/actions/workflows/go.yml/badge.svg)](https://github.com/MinatoAka/go-indodax/actions/workflows/go.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Saweria](https://img.shields.io/badge/Support-Saweria-FF5722?logo=buy-me-a-coffee&logoColor=white)](https://saweria.co/AKaAturDompet)

SDK Go untuk [Indodax](https://indodax.com): Trade API v2, request signing, dan data pasar publik.

Modul ini terdiri dari tiga package yang dapat dipakai secara terpisah:

| Package | Import | Fungsi |
|---|---|---|
| `indodax` | `github.com/MinatoAka/go-indodax` | Market order, saldo, riwayat trade, ticker, daftar pair |
| `auth` | `github.com/MinatoAka/go-indodax/auth` | HMAC-SHA256/512, verifikasi signature, canonical query string |
| `market` | `github.com/MinatoAka/go-indodax/market` | Candle harian, daftar pair publik, jam server |

## Fitur

- Helper market order terpisah untuk BUY (nominal IDR) dan SELL (jumlah aset).
- Angka uang direpresentasikan dengan `json.Number` atau string mentah agar presisi tidak hilang.
- Signing request dengan HMAC-SHA256/512 dan query string yang sudah diurutkan.
- Candle harian yang sudah divalidasi: hanya candle tutup, terurut, bebas duplikat, dan bersih dari outlier.
- Transport dengan retry, rate limit, timeout, dan DNS-over-HTTPS melalui [`myhttp`](https://github.com/MinatoAka/myhttp).
- Hanya bergantung pada standard library Go dan `myhttp`.

## Instalasi

```bash
go get github.com/MinatoAka/go-indodax@v0.1.2
```

Membutuhkan Go 1.26 atau lebih baru.

## Trade API

```go
client, err := indodax.New(apiKey, secretKey)
if err != nil {
    return err
}
defer client.CloseIdleConnections()

ctx := context.Background()

balances, err := client.Balances(ctx, "btcidr")
order, err := client.PlaceMarketBuy(ctx, "btcidr", 100_000)
order, err = client.PlaceMarketSell(ctx, "btcidr", "0.00030391")
```

Opsi transport dapat diatur saat inisialisasi:

```go
client, err := indodax.New(apiKey, secretKey,
    indodax.WithRetry(3, time.Second),
    indodax.WithRateLimit(5),
    indodax.WithTimeout(15*time.Second),
)
```

## Request signing

```go
payload := auth.BuildQuery(map[string]string{
    "symbol": "btcidr",
    "side":   "buy",
})
signature := auth.SignSHA256(payload, secret)
```

`BuildQuery` mengurutkan key secara abjad, melakukan URL-encoding pada value, dan melewati value kosong. Signature yang dihasilkan berupa hex lowercase.

Untuk memvalidasi signature dari pihak lain:

```go
ok := auth.VerifySHA256(payload, secret, signature)
```

## Data pasar

```go
ctx := context.Background()

// Candle harian yang sudah tutup.
candles, err := market.FetchDaily(ctx, "btcidr", 365)

// Rentang tanggal tertentu.
candles, err = market.FetchRange(ctx, "btcidr",
    time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
    time.Now().UTC(),
)

pairs, err := market.ActiveIDRPairs(ctx)
serverTime, err := market.ServerTimeString(ctx)
```

### Konfigurasi client

```go
mc := market.New(
    market.WithBaseURL("https://indodax.com"),
    // Opsional: gunakan transport sendiri.
    // market.WithHTTPClient(myhttp.New(...)),
)

candles, err := mc.FetchDaily(ctx, "btcidr", 365)
```

Konfigurasi default: retry 3x, rate limit 5 request/detik, timeout 15 detik, dan DNS-over-HTTPS Cloudflare.

### Kualitas data candle

`market` menerapkan aturan validasi berikut pada setiap respons:

- Hanya candle yang sudah tutup; candle hari berjalan dibuang.
- Timestamp detik maupun milidetik dinormalisasi ke UTC.
- OHLC harus positif dan konsisten: `high >= max(open, close)` dan `low <= min(open, close)`.
- Volume `0` diterima; volume negatif, NaN, atau Inf ditolak.
- Hasil diurutkan naik berdasarkan tanggal dan bebas duplikat.
- Outlier dibersihkan: body di luar band 2x (5x di ujung data) dibuang, wick ekstrem dipotong ke band.
- Jika tidak ada candle valid, fungsi mengembalikan error.

Tipe `market.Candle` adalah struct mandiri:

```go
type Candle struct {
    Date   string
    Pair   string
    Open   float64
    High   float64
    Low    float64
    Close  float64
    Volume float64
}
```

## Presisi angka

Untuk endpoint privat, gunakan `json.Number` atau string mentah saat mengirim jumlah aset. Mengonversi nilai seperti `BalanceResult.AssetRaw` ke `float64` dapat mengubah presisi dan menyebabkan order ditolak.

## Test

```bash
gofmt -l .
go vet ./...
go test -race -count=1 ./...
```

Seluruh test berjalan offline menggunakan `httptest`, tanpa API key maupun koneksi ke Indodax.

## Lisensi

MIT. Lihat [LICENSE](LICENSE).
