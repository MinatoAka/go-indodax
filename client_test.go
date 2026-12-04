package indodax

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url" // ← Diperlukan untuk parsing query/body di validator
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MinatoAka/go-indodax/auth"
)

// setupTestServer membuat mock server dinamis.
// Karena BaseURL sekarang 'var', kita bisa override sebelum create client.
func setupTestServer(t *testing.T, handler http.HandlerFunc) (*Client, func()) {
	ts := httptest.NewServer(handler)

	// Simpan nilai asli untuk restore nanti (cleanup)
	oldPriv := BaseURLPrivate
	oldPub := BaseURLPublic

	// Override global vars agar Client mengarah ke localhost mock
	BaseURLPrivate = ts.URL + "/api/v2"
	BaseURLPublic = ts.URL + "/api"

	client, err := New("test-api-key", "test-secret-key")
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	cleanup := func() {
		BaseURLPrivate = oldPriv
		BaseURLPublic = oldPub
		ts.Close()
	}

	return client, cleanup
}

func TestBalances_SigningAndParsing(t *testing.T) {
	expectedIDR := 1500000.0
	expectedAssetRaw := "0.00030391"

	handler := func(w http.ResponseWriter, r *http.Request) {
		// 1. Validasi Method & Path
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET, got %s", r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/account") {
			t.Errorf("Expected path ending with /account, got %s", r.URL.Path)
		}

		// 2. Validasi Headers
		apiKey := r.Header.Get("X-APIKEY")
		signature := r.Header.Get("Sign")

		if apiKey != "test-api-key" {
			t.Errorf("Wrong API Key: %s", apiKey)
		}

		// 3. Validasi Signature Logic
		// Reconstruct expected signature from query params
		queryParams := r.URL.Query()
		paramsMap := make(map[string]string)
		for k, v := range queryParams {
			paramsMap[k] = v[0]
		}

		canonicalQuery := auth.BuildQuery(paramsMap)
		expectedSig := auth.SignSHA256(canonicalQuery, "test-secret-key")

		if signature != expectedSig {
			t.Errorf("Signature mismatch.\nGot:  %s\nWant: %s\nCanonical: %s", signature, expectedSig, canonicalQuery)
		}

		// 4. Return Mock Response
		resp := map[string]interface{}{
			"balances": []map[string]string{
				{"asset": "IDR", "free": "1500000"},
				{"asset": "ETH", "free": expectedAssetRaw},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	res, err := client.Balances(context.Background(), "ethidr")
	if err != nil {
		t.Fatalf("Balances error: %v", err)
	}

	if res.IDR != expectedIDR {
		t.Errorf("IDR Mismatch. Got: %f, Want: %f", res.IDR, expectedIDR)
	}
	if res.AssetRaw != expectedAssetRaw {
		t.Errorf("AssetRaw Mismatch. Got: %s, Want: %s", res.AssetRaw, expectedAssetRaw)
	}
}

func TestSubmitOrder_PostBodySigning(t *testing.T) {
	expectedQty := "0.00030391"

	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("Expected POST, got %s", r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/order") {
			t.Errorf("Expected path ending with /order, got %s", r.URL.Path)
		}
		if r.URL.RawQuery != "" {
			t.Errorf("POST request should NOT have query parameters. Got: ?%s", r.URL.RawQuery)
		}

		bodyBytes, _ := io.ReadAll(r.Body)
		bodyStr := string(bodyBytes)

		formValues, _ := url.ParseQuery(bodyStr)
		qty := formValues.Get("quantity")
		if qty != expectedQty {
			t.Errorf("Quantity mismatch in body. Got: %s, Want: %s", qty, expectedQty)
		}

		signature := r.Header.Get("Sign")
		expectedSig := auth.SignSHA256(bodyStr, "test-secret-key")

		if signature != expectedSig {
			t.Errorf("Signature mismatch for POST.\nGot:  %s\nWant: %s\nBody: %s", signature, expectedSig, bodyStr)
		}

		resp := map[string]interface{}{
			"orderId":             123456789,
			"origQty":             expectedQty,
			"executedQty":         "0.00030391",
			"cummulativeQuoteQty": "10.15",
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	reqPayload := SubmitOrderRequest{
		Symbol:   "ethidr",
		Side:     "SELL",
		Quantity: expectedQty,
	}

	res, err := client.SubmitOrder(context.Background(), reqPayload)
	if err != nil {
		t.Fatalf("SubmitOrder error: %v", err)
	}

	if res.OrderID != 123456789 {
		t.Errorf("OrderID Mismatch. Got: %d", res.OrderID)
	}
	if got := res.OrigQty.String(); got != expectedQty {
		t.Errorf("OrigQty Mismatch. Got: %s, Want: %s", got, expectedQty)
	}
	if got := res.ExecutedQty.String(); got != expectedQty {
		t.Errorf("ExecutedQty Mismatch. Got: %s, Want: %s", got, expectedQty)
	}
	if got := res.CummulativeQuoteQty.String(); got != "10.15" {
		t.Errorf("CummulativeQuoteQty Mismatch. Got: %s, Want: 10.15", got)
	}
}

func TestSubmitOrder_Validation(t *testing.T) {
	client, err := New("key", "secret")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	tests := []struct {
		name string
		req  SubmitOrderRequest
		want string
	}{
		{"empty symbol", SubmitOrderRequest{Side: "BUY", QuoteOrderQty: "1000"}, "symbol"},
		{"invalid side", SubmitOrderRequest{Symbol: "ETHIDR", Side: "HOLD", QuoteOrderQty: "1000"}, "side"},
		{"buy without quote", SubmitOrderRequest{Symbol: "ETHIDR", Side: "BUY"}, "quoteOrderQty"},
		{"buy with quantity", SubmitOrderRequest{Symbol: "ETHIDR", Side: "BUY", QuoteOrderQty: "1000", Quantity: "1"}, "cannot use quantity"},
		{"sell without quantity", SubmitOrderRequest{Symbol: "ETHIDR", Side: "SELL"}, "quantity"},
		{"sell with quote", SubmitOrderRequest{Symbol: "ETHIDR", Side: "SELL", Quantity: "1", QuoteOrderQty: "1000"}, "cannot use quoteOrderQty"},
		{"zero quantity", SubmitOrderRequest{Symbol: "ETHIDR", Side: "SELL", Quantity: "0"}, "quantity"},
		{"bad quantity", SubmitOrderRequest{Symbol: "ETHIDR", Side: "SELL", Quantity: "abc"}, "quantity"},
		{"negative quote", SubmitOrderRequest{Symbol: "ETHIDR", Side: "BUY", QuoteOrderQty: "-1"}, "quoteOrderQty"},
		{"bad client id", SubmitOrderRequest{Symbol: "ETHIDR", Side: "SELL", Quantity: "1", NewClientOrderID: "bad$id"}, "newClientOrderId"},
		{"client id too long", SubmitOrderRequest{Symbol: "ETHIDR", Side: "SELL", Quantity: "1", NewClientOrderID: strings.Repeat("a", 37)}, "newClientOrderId"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.SubmitOrder(context.Background(), tt.req)
			if err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}

func TestPlaceMarketBuy_IntegerQuoteQty(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))

		if got := form.Get("side"); got != "BUY" {
			t.Errorf("Side mismatch. Got: %s, Want: BUY", got)
		}
		if got := form.Get("quoteOrderQty"); got != "100000" {
			t.Errorf("QuoteOrderQty mismatch. Got: %s, Want: 100000", got)
		}
		if got := form.Get("quantity"); got != "" {
			t.Errorf("BUY should not send quantity. Got: %s", got)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"orderId":     1,
			"fullOrderId": "ethidr-market-1",
			"executedQty": "0.1",
		})
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	res, err := client.PlaceMarketBuy(context.Background(), "ethidr", 100000.00)
	if err != nil {
		t.Fatalf("PlaceMarketBuy error: %v", err)
	}
	if res.OrderID != 1 {
		t.Errorf("OrderID mismatch. Got: %d, Want: 1", res.OrderID)
	}
}

func TestPlaceMarketBuy_InvalidAmount(t *testing.T) {
	client, err := New("key", "secret")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	for _, amount := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := client.PlaceMarketBuy(context.Background(), "ethidr", amount); err == nil {
			t.Errorf("amount %v: expected error, got nil", amount)
		}
	}
}

func TestSubmitOrder_NewClientOrderID(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))

		if got := form.Get("symbol"); got != "ETHIDR" {
			t.Errorf("Symbol mismatch. Got: %s, Want: ETHIDR", got)
		}
		if got := form.Get("newClientOrderId"); got != "bot-buy-1" {
			t.Errorf("NewClientOrderId mismatch. Got: %s, Want: bot-buy-1", got)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"orderId": 2})
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	_, err := client.SubmitOrder(context.Background(), SubmitOrderRequest{
		Symbol:           "ethidr",
		Side:             "BUY",
		QuoteOrderQty:    "100000",
		NewClientOrderID: "bot-buy-1",
	})
	if err != nil {
		t.Fatalf("SubmitOrder error: %v", err)
	}
}

func TestWithRetryPOST(t *testing.T) {
	var attempts atomic.Int32
	handler := func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"orderId": 1})
	}
	ts := httptest.NewServer(http.HandlerFunc(handler))
	defer ts.Close()

	client, err := New("key", "secret",
		WithBaseURLPrivate(ts.URL),
		WithRetry(1, 10*time.Millisecond),
		WithRetryPOST(true),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := client.PlaceMarketBuy(context.Background(), "ethidr", 100000); err != nil {
		t.Fatalf("expected retry POST to succeed: %v", err)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("attempts = %d, want 2", got)
	}
}

func TestTicker_PublicNoAuth(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		// 1. PASTIKAN PUBLIC ENDPOINT TIDAK MENGIRIM HEADER AUTH
		if r.Header.Get("X-APIKEY") != "" {
			t.Error("Public endpoint should not send X-APIKEY")
		}
		if r.Header.Get("Sign") != "" {
			t.Error("Public endpoint should not send Sign")
		}

		// 2. REAL RESPONSE FORMAT (TAPI v2): Flat object, hanya symbol & price
		resp := map[string]interface{}{
			"symbol": "ETHIDR",
			"price":  "33570000",
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	// Panggil fungsi Ticker yang sudah diupdate
	res, err := client.Ticker(context.Background(), "ethidr")
	if err != nil {
		t.Fatalf("Ticker error: %v", err)
	}

	// 3. VALIDASI FIELD BARU (Flat Access, Langsung dari Struct)

	// Cek Symbol
	if res.Symbol != "ETHIDR" {
		t.Errorf("Symbol Mismatch. Got: %s, Want: ETHIDR", res.Symbol)
	}

	// Cek Price (sebagai string/json.Number)
	if res.Price.String() != "33570000" {
		t.Errorf("Price Mismatch. Got: %s, Want: 33570000", res.Price.String())
	}

	// 4. OPSIONAL: Validasi konversi ke float64 (untuk memastikan json.Number aman dipakai kalkulasi)
	priceFloat, errParse := res.Price.Float64()
	if errParse != nil {
		t.Fatalf("Failed to parse Price to float64: %v", errParse)
	}
	if priceFloat != 33570000.0 {
		t.Errorf("Price Float Mismatch. Got: %f, Want: 33570000.0", priceFloat)
	}
}

func TestTicker_TrimsPair(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("symbol"); got != "ETHIDR" {
			t.Errorf("symbol mismatch. Got: %q, Want: ETHIDR", got)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"symbol": "ETHIDR",
			"price":  "33570000",
		})
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	if _, err := client.Ticker(context.Background(), "  ethidr  "); err != nil {
		t.Fatalf("Ticker error: %v", err)
	}
}

func TestDNSFallback_DefaultOn(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"symbol": "ETHIDR",
			"price":  "33570000",
		})
	}
	ts := httptest.NewServer(http.HandlerFunc(handler))
	defer ts.Close()

	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}

	oldPriv := BaseURLPrivate
	defer func() { BaseURLPrivate = oldPriv }()
	BaseURLPrivate = "http://localhost:" + u.Port() + "/api/v2"

	// DoH sengaja diarahkan ke port yang tidak ada. Dengan fallback default on,
	// resolver harus otomatis pindah ke DNS sistem dan request tetap sukses.
	client, err := New("key", "secret", WithDNS("http://127.0.0.1:1/dns-query"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := client.Ticker(ctx, "ethidr"); err != nil {
		t.Fatalf("expected fallback ke DNS sistem, got: %v", err)
	}
}

func TestAttemptTimeout(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}
	ts := httptest.NewServer(http.HandlerFunc(handler))
	defer ts.Close()

	oldPriv := BaseURLPrivate
	defer func() { BaseURLPrivate = oldPriv }()
	BaseURLPrivate = ts.URL + "/api/v2"

	client, err := New("key", "secret", WithAttemptTimeout(100*time.Millisecond), WithRetry(0, 0))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	start := time.Now()
	if _, err := client.Ticker(context.Background(), "ethidr"); err == nil {
		t.Fatal("expected timeout error, got nil")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("attempt timeout too slow: %v", elapsed)
	}
}

func TestWithBaseURLPerClient(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/ticker/price", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"symbol": "ETHIDR", "price": "33570000"})
	})
	mux.HandleFunc("/api/pairs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]map[string]interface{}{
			{"id": "ethidr", "trade_min_traded_currency": 0.0001},
		})
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// Global sengaja diarahkan ke port mati; opsi per-client harus menang.
	oldPriv, oldPub := BaseURLPrivate, BaseURLPublic
	defer func() {
		BaseURLPrivate = oldPriv
		BaseURLPublic = oldPub
	}()
	BaseURLPrivate = "http://127.0.0.1:1"
	BaseURLPublic = "http://127.0.0.1:1"

	client, err := New("key", "secret",
		WithBaseURLPrivate(ts.URL+"/"),
		WithBaseURLPublic(ts.URL+"/"),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := client.Ticker(context.Background(), "ethidr"); err != nil {
		t.Fatalf("Ticker error: %v", err)
	}

	pairs, err := client.Pairs(context.Background())
	if err != nil {
		t.Fatalf("Pairs error: %v", err)
	}
	if len(pairs) != 1 || pairs[0].ID != "ETHIDR" {
		t.Fatalf("Pairs mismatch: %+v", pairs)
	}
}

func TestSignedRequest_RecvWindow(t *testing.T) {
	type signedParams struct {
		recvWindow string
		timestamp  string
	}
	gotCh := make(chan signedParams, 2)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		gotCh <- signedParams{recvWindow: q.Get("recvWindow"), timestamp: q.Get("timestamp")}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"balances": []interface{}{}})
	}))
	defer ts.Close()

	// Default: recvWindow otomatis mengikuti timeout + 1s.
	client, err := New("key", "secret", WithBaseURLPrivate(ts.URL), WithTimeout(25*time.Second))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := client.Balances(context.Background(), "ethidr"); err != nil {
		t.Fatalf("Balances: %v", err)
	}
	got := <-gotCh
	if got.recvWindow != "26000" {
		t.Errorf("auto recvWindow = %q, want 26000", got.recvWindow)
	}
	if got.timestamp == "" {
		t.Error("timestamp kosong")
	}

	// Override manual harus menang.
	client, err = New("key", "secret", WithBaseURLPrivate(ts.URL), WithRecvWindow(7000))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := client.Balances(context.Background(), "ethidr"); err != nil {
		t.Fatalf("Balances: %v", err)
	}
	got = <-gotCh
	if got.recvWindow != "7000" {
		t.Errorf("override recvWindow = %q, want 7000", got.recvWindow)
	}
}

func TestDoRequest_ErrorBodyTruncated(t *testing.T) {
	big := strings.Repeat("x", 100_000)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, big)
	}))
	defer ts.Close()

	client, err := New("key", "secret", WithBaseURLPrivate(ts.URL), WithRetry(0, 0))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = client.Ticker(context.Background(), "ethidr")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if len(err.Error()) > 1200 {
		t.Errorf("error message too long: %d bytes", len(err.Error()))
	}
	if !strings.Contains(err.Error(), "(truncated)") {
		t.Errorf("expected truncated marker, got: %s", err.Error())
	}
}

func TestBalances_EmptyPair(t *testing.T) {
	client, err := New("key", "secret")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := client.Balances(context.Background(), "   "); err == nil {
		t.Fatal("expected error for empty pair, got nil")
	}
}

func TestTicker_APIErrorOn200(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"code": -1121,
			"msg":  "Invalid symbol.",
		})
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	_, err := client.Ticker(context.Background(), "invalidpair")
	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	var apiErr *IndodaxError
	if !errors.As(err, &apiErr) {
		t.Fatalf("Expected *IndodaxError, got %T: %v", err, err)
	}
	if apiErr.Code != -1121 {
		t.Errorf("Error Code Mismatch. Got: %d, Want: -1121", apiErr.Code)
	}
}

func TestTradeHistory_SigningAndParsing(t *testing.T) {
	expectedSymbol := "ethidr"
	expectedFullOrderID := "ethidr-market-6423"
	expectedPrice := "33570000"
	expectedQty := "0.00030391"

	handler := func(w http.ResponseWriter, r *http.Request) {
		// 1. Validasi Method & Path
		if r.Method != http.MethodGet {
			t.Errorf("Expected GET, got %s", r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/myTrades") {
			t.Errorf("Expected path ending with /myTrades, got %s", r.URL.Path)
		}

		// 2. Validasi Headers
		apiKey := r.Header.Get("X-APIKEY")
		signature := r.Header.Get("Sign")

		if apiKey != "test-api-key" {
			t.Errorf("Wrong API Key: %s", apiKey)
		}

		// 3. Validasi Query Params & Signature Logic
		queryParams := r.URL.Query()

		// Cek parameter wajib & filter (Symbol harus lowercase sesuai implementasi di private.go)
		if gotSymbol := queryParams.Get("symbol"); gotSymbol != expectedSymbol {
			t.Errorf("Symbol mismatch. Got: %s, Want: %s", gotSymbol, expectedSymbol)
		}
		if gotFullOrderID := queryParams.Get("orderId"); gotFullOrderID != expectedFullOrderID {
			t.Errorf("OrderID mismatch. Got: %s, Want: %s", gotFullOrderID, expectedFullOrderID)
		}

		// Reconstruct signature
		paramsMap := make(map[string]string)
		for k, v := range queryParams {
			paramsMap[k] = v[0]
		}

		canonicalQuery := auth.BuildQuery(paramsMap)
		expectedSig := auth.SignSHA256(canonicalQuery, "test-secret-key")

		if signature != expectedSig {
			t.Errorf("Signature mismatch.\nGot:  %s\nWant: %s\nCanonical: %s", signature, expectedSig, canonicalQuery)
		}

		// 4. Return Mock Response (sesuai format TAPI v2)
		resp := map[string]interface{}{
			"data": []map[string]interface{}{
				{
					"tradeId":         "72057594037936570",
					"orderId":         expectedFullOrderID,
					"clientOrderId":   "clientx-1",
					"symbol":          expectedSymbol,
					"price":           expectedPrice,
					"qty":             expectedQty,
					"quoteQty":        "10.20",
					"commission":      "0.01",
					"commissionAsset": "idr",
					"isBuyer":         true,
					"isMaker":         false,
					"time":            1723442692520,
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	req := TradeHistoryRequest{
		Symbol:      "ETHIDR", // Testing case-insensitivity (harusnya diconvert ke lowercase di private.go)
		FullOrderID: expectedFullOrderID,
	}

	trades, err := client.TradeHistory(context.Background(), req)
	if err != nil {
		t.Fatalf("TradeHistory error: %v", err)
	}

	if len(trades) != 1 {
		t.Fatalf("Expected 1 trade, got %d", len(trades))
	}

	trade := trades[0]

	// Validasi parsing json.Number (Presisi tetap aman)
	if trade.Price.String() != expectedPrice {
		t.Errorf("Price Mismatch. Got: %s, Want: %s", trade.Price.String(), expectedPrice)
	}
	if trade.Qty.String() != expectedQty {
		t.Errorf("Qty Mismatch. Got: %s, Want: %s", trade.Qty.String(), expectedQty)
	}
	if !trade.IsBuyer {
		t.Errorf("IsBuyer should be true")
	}
	if trade.OrderID != expectedFullOrderID {
		t.Errorf("OrderID Mismatch. Got: %s, Want: %s", trade.OrderID, expectedFullOrderID)
	}
}

func TestBalances_ParseError(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"balances": []map[string]string{
				{"asset": "IDR", "free": "not-a-number"},
			},
		})
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	if _, err := client.Balances(context.Background(), "ethidr"); err == nil {
		t.Fatal("expected parse error, got nil")
	}
}

func TestSubmitOrder_HTTP400APIError(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"code": -1130,
			"msg":  "Invalid parameter value.",
		})
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	_, err := client.PlaceMarketBuy(context.Background(), "ethidr", 100000)
	if err == nil {
		t.Fatal("expected API error, got nil")
	}

	var apiErr *IndodaxError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *IndodaxError via errors.As, got %T: %v", err, err)
	}
	if apiErr.Code != -1130 {
		t.Errorf("Error Code Mismatch. Got: %d, Want: -1130", apiErr.Code)
	}
}

func TestTradeHistory_Validation(t *testing.T) {
	client, err := New("key", "secret")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	tests := []TradeHistoryRequest{
		{Symbol: "ethidr", Limit: 5},
		{Symbol: "ethidr", Limit: 1001},
		{Symbol: "ethidr", Sort: "random"},
		{Symbol: "   "},
		{Symbol: "ethidr", StartTime: -1},
		{Symbol: "ethidr", StartTime: 2000, EndTime: 1000},
	}

	for _, req := range tests {
		if _, err := client.TradeHistory(context.Background(), req); err == nil {
			t.Errorf("expected validation error for %+v, got nil", req)
		}
	}
}

func TestTradeHistory_APIError(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Indodax sering return 200 OK tapi body-nya JSON error, atau 400 Bad Request.
		// checkAPIError handle keduanya selama body-nya JSON error.
		resp := map[string]interface{}{
			"code": -1121,
			"msg":  "Invalid symbol.",
		}
		json.NewEncoder(w).Encode(resp)
	}

	client, cleanup := setupTestServer(t, handler)
	defer cleanup()

	req := TradeHistoryRequest{
		Symbol: "invalidpair",
	}

	_, err := client.TradeHistory(context.Background(), req)
	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	// Error dibungkus dengan konteks endpoint, jadi pakai errors.As.
	var apiErr *IndodaxError
	if !errors.As(err, &apiErr) {
		t.Fatalf("Expected *IndodaxError, got %T: %v", err, err)
	}

	if apiErr.Code != -1121 {
		t.Errorf("Error Code Mismatch. Got: %d, Want: -1121", apiErr.Code)
	}
	if apiErr.Msg != "Invalid symbol." {
		t.Errorf("Error Msg Mismatch. Got: %s, Want: Invalid symbol.", apiErr.Msg)
	}
}
