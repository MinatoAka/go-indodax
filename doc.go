// Package indodax adalah SDK Go untuk Official Indodax Trade API v2.
//
// Package ini fokus pada eksekusi order dan data akun: market order BUY/SELL,
// saldo, riwayat trade, ticker, dan daftar pair. Semua angka uang memakai
// json.Number atau string mentah supaya presisi tidak hilang.
//
// Untuk data pasar (candle harian, daftar pair publik, jam server) gunakan
// subpackage market. Untuk signing request gunakan subpackage auth.
//
// Contoh:
//
//	client, err := indodax.New(apiKey, secretKey)
//	if err != nil {
//		return err
//	}
//	defer client.CloseIdleConnections()
//
//	order, err := client.PlaceMarketBuy(ctx, "btcidr", 100_000)
package indodax
