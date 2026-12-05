package market

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MinatoAka/myhttp"
)

// newTestClient membuat Client yang mengarah ke httptest server tanpa retry,
// supaya test error tidak menunggu backoff.
func newTestClient(t *testing.T, mux *http.ServeMux) *Client {
	t.Helper()
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return New(
		WithBaseURL(ts.URL),
		WithHTTPClient(myhttp.New(myhttp.WithRetry(0, 0))),
	)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func TestFetchDailyFiltersPartialSortsAndDedupes(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	yesterday := today.AddDate(0, 0, -1)
	twoDaysAgo := today.AddDate(0, 0, -2)
	threeDaysAgo := today.AddDate(0, 0, -3)

	mux := http.NewServeMux()
	mux.HandleFunc(historyPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if got := q.Get("symbol"); got != "bnbidr" {
			t.Errorf("symbol = %q, want bnbidr", got)
		}
		if got := q.Get("tf"); got != "1D" {
			t.Errorf("tf = %q, want 1D", got)
		}

		// Sengaja tidak berurutan, ada duplikat, candle partial, dan body rusak.
		writeJSON(w, []map[string]any{
			{"Time": yesterday.Unix(), "Open": 100, "High": 110, "Low": 90, "Close": 105, "Volume": 10},
			{"Time": today.Unix(), "Open": 105, "High": 120, "Low": 100, "Close": 115, "Volume": 5}, // partial
			{"Time": twoDaysAgo.Unix(), "Open": 90, "High": 95, "Low": 85, "Close": 92, "Volume": 7},
			{"Time": yesterday.Unix(), "Open": 100, "High": 111, "Low": 90, "Close": 106, "Volume": 11}, // duplikat
			{"Time": threeDaysAgo.Unix(), "Open": 1, "High": 95, "Low": 1, "Close": 92, "Volume": 7},    // body rusak
		})
	})

	client := newTestClient(t, mux)
	candles, err := client.FetchDaily(context.Background(), "BNBIDR", 7)
	if err != nil {
		t.Fatalf("FetchDaily: %v", err)
	}

	if len(candles) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(candles), candles)
	}
	if candles[0].Date != twoDaysAgo.Format(dateLayout) || candles[1].Date != yesterday.Format(dateLayout) {
		t.Fatalf("urutan tanggal salah: %s, %s", candles[0].Date, candles[1].Date)
	}
	if candles[1].Close != 106 || candles[1].Volume != 11 {
		t.Fatalf("duplikat harus memakai baris terakhir: %+v", candles[1])
	}
	if candles[0].Pair != "bnbidr" {
		t.Fatalf("Pair = %q, want bnbidr (lowercase)", candles[0].Pair)
	}
}

func TestFetchDailySanitizesBrokenRows(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	base := today.AddDate(0, 0, -3)

	mux := http.NewServeMux()
	mux.HandleFunc(historyPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, []map[string]any{
			{"Time": base.Unix(), "Open": 44_000_000, "High": 44_500_000, "Low": 43_500_000, "Close": 44_100_000, "Volume": 1},
			{"Time": base.AddDate(0, 0, 1).Unix(), "Open": 44_100_000, "High": 1_000_000_000, "Low": 43_800_000, "Close": 44_000_000, "Volume": 1},
			{"Time": base.AddDate(0, 0, 2).Unix(), "Open": 44_000_000, "High": 44_300_000, "Low": 43_900_000, "Close": 44_200_000, "Volume": 1},
		})
	})

	client := newTestClient(t, mux)
	candles, err := client.FetchDaily(context.Background(), "btcidr", 7)
	if err != nil {
		t.Fatalf("FetchDaily: %v", err)
	}
	if len(candles) != 3 {
		t.Fatalf("len = %d, want 3; wick ekstrem jangan membuang candle", len(candles))
	}
	if candles[1].High >= 1_000_000_000 {
		t.Fatalf("High tidak dipotong: %v", candles[1].High)
	}
}

func TestFetchDailyRejectsEmptyResult(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)

	mux := http.NewServeMux()
	mux.HandleFunc(historyPath, func(w http.ResponseWriter, r *http.Request) {
		// Semua baris tidak valid (body nol / partial).
		writeJSON(w, []map[string]any{
			{"Time": today.Unix(), "Open": 1, "High": 2, "Low": 1, "Close": 2, "Volume": 1},
		})
	})

	client := newTestClient(t, mux)
	if _, err := client.FetchDaily(context.Background(), "btcidr", 7); err == nil {
		t.Fatal("expected error saat tidak ada candle valid")
	}
}

func TestFetchDailyValidation(t *testing.T) {
	called := false
	mux := http.NewServeMux()
	mux.HandleFunc(historyPath, func(w http.ResponseWriter, r *http.Request) {
		called = true
		writeJSON(w, []map[string]any{})
	})
	client := newTestClient(t, mux)

	cases := []struct {
		pair string
		days int
	}{
		{"", 7},
		{"   ", 7},
		{"btcidr", 0},
		{"btcidr", -1},
	}
	for _, tc := range cases {
		if _, err := client.FetchDaily(context.Background(), tc.pair, tc.days); err == nil {
			t.Fatalf("pair=%q days=%d: expected error", tc.pair, tc.days)
		}
	}
	if called {
		t.Fatal("validasi parameter seharusnya gagal sebelum request HTTP")
	}
}

func TestFetchDailyHTTPError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(historyPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("server sedang down"))
	})

	client := newTestClient(t, mux)
	_, err := client.FetchDaily(context.Background(), "btcidr", 7)
	if err == nil {
		t.Fatal("expected HTTP error")
	}
	if !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("error = %q, want mengandung HTTP 500", err)
	}
}

func TestFetchDailyInvalidJSON(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(historyPath, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>bukan json</html>"))
	})

	client := newTestClient(t, mux)
	if _, err := client.FetchDaily(context.Background(), "btcidr", 7); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestFetchRangeSendsDayAlignedParams(t *testing.T) {
	from := time.Date(2025, 1, 10, 13, 45, 0, 0, time.UTC)
	to := time.Date(2025, 2, 20, 8, 30, 0, 0, time.UTC)

	var gotFrom, gotTo string
	mux := http.NewServeMux()
	mux.HandleFunc(historyPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		gotFrom, gotTo = q.Get("from"), q.Get("to")
		writeJSON(w, []map[string]any{
			{"Time": time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC).Unix(), "Open": 100, "High": 110, "Low": 90, "Close": 105, "Volume": 1},
		})
	})

	client := newTestClient(t, mux)
	if _, err := client.FetchRange(context.Background(), "btcidr", from, to); err != nil {
		t.Fatalf("FetchRange: %v", err)
	}

	wantFrom := strconv.FormatInt(time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC).Unix(), 10)
	wantTo := strconv.FormatInt(time.Date(2025, 2, 20, 0, 0, 0, 0, time.UTC).Unix(), 10)
	if gotFrom != wantFrom || gotTo != wantTo {
		t.Fatalf("from/to = %s/%s, want %s/%s", gotFrom, gotTo, wantFrom, wantTo)
	}
}

func TestFetchRangeValidation(t *testing.T) {
	client := New(WithBaseURL("http://127.0.0.1:1"))
	valid := time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC)

	cases := []struct {
		name     string
		from, to time.Time
	}{
		{"from kosong", time.Time{}, valid},
		{"to kosong", valid, time.Time{}},
		{"from sama dengan to", valid, valid},
		{"from setelah to", valid.AddDate(0, 0, 1), valid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := client.FetchRange(context.Background(), "btcidr", tc.from, tc.to); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestFetchRangeClampsFutureToToday(t *testing.T) {
	future := time.Now().UTC().AddDate(1, 0, 0)
	from := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	today := time.Now().UTC().Truncate(24 * time.Hour)

	var gotTo string
	mux := http.NewServeMux()
	mux.HandleFunc(historyPath, func(w http.ResponseWriter, r *http.Request) {
		gotTo = r.URL.Query().Get("to")
		writeJSON(w, []map[string]any{
			{"Time": from.Unix(), "Open": 100, "High": 110, "Low": 90, "Close": 105, "Volume": 1},
		})
	})

	client := newTestClient(t, mux)
	if _, err := client.FetchRange(context.Background(), "btcidr", from, future); err != nil {
		t.Fatalf("FetchRange: %v", err)
	}
	if want := strconv.FormatInt(today.Unix(), 10); gotTo != want {
		t.Fatalf("to = %s, want %s (hari ini)", gotTo, want)
	}
}

// FetchDailyAt dan FetchRangeAt harus memakai `now` yang di-inject, bukan jam
// perangkat. Dipakai bot supaya batas hari konsisten dengan jam server Indodax.
func TestFetchDailyAtUsesInjectedNow(t *testing.T) {
	fakeNow := time.Date(2030, 5, 10, 12, 0, 0, 0, time.UTC)
	today := fakeNow.Truncate(24 * time.Hour)
	yesterday := today.AddDate(0, 0, -1)

	var gotFrom, gotTo string
	mux := http.NewServeMux()
	mux.HandleFunc(historyPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		gotFrom, gotTo = q.Get("from"), q.Get("to")
		writeJSON(w, []map[string]any{
			{"Time": yesterday.Unix(), "Open": 100, "High": 110, "Low": 90, "Close": 105, "Volume": 10},
			{"Time": today.Unix(), "Open": 105, "High": 120, "Low": 100, "Close": 115, "Volume": 5}, // partial
		})
	})

	client := newTestClient(t, mux)
	candles, err := client.FetchDailyAt(context.Background(), "btcidr", 7, fakeNow)
	if err != nil {
		t.Fatalf("FetchDailyAt: %v", err)
	}
	if len(candles) != 1 || candles[0].Date != yesterday.Format(dateLayout) {
		t.Fatalf("candles = %+v, want hanya candle %s", candles, yesterday.Format(dateLayout))
	}

	wantFrom := strconv.FormatInt(today.AddDate(0, 0, -7).Unix(), 10)
	wantTo := strconv.FormatInt(today.Unix(), 10)
	if gotFrom != wantFrom || gotTo != wantTo {
		t.Fatalf("from/to = %s/%s, want %s/%s", gotFrom, gotTo, wantFrom, wantTo)
	}

	if _, err := client.FetchDailyAt(context.Background(), "btcidr", 7, time.Time{}); err == nil {
		t.Fatal("expected error saat now kosong")
	}
}

func TestFetchRangeAtClampsFutureToInjectedNow(t *testing.T) {
	fakeNow := time.Date(2030, 5, 10, 12, 0, 0, 0, time.UTC)
	today := fakeNow.Truncate(24 * time.Hour)
	from := today.AddDate(0, 0, -10)
	future := today.AddDate(0, 0, 30)

	var gotTo string
	mux := http.NewServeMux()
	mux.HandleFunc(historyPath, func(w http.ResponseWriter, r *http.Request) {
		gotTo = r.URL.Query().Get("to")
		writeJSON(w, []map[string]any{
			{"Time": from.Unix(), "Open": 100, "High": 110, "Low": 90, "Close": 105, "Volume": 1},
		})
	})

	client := newTestClient(t, mux)
	if _, err := client.FetchRangeAt(context.Background(), "btcidr", from, future, fakeNow); err != nil {
		t.Fatalf("FetchRangeAt: %v", err)
	}
	if want := strconv.FormatInt(today.Unix(), 10); gotTo != want {
		t.Fatalf("to = %s, want %s (di-clamp ke hari `now`)", gotTo, want)
	}

	if _, err := client.FetchRangeAt(context.Background(), "btcidr", from, future, time.Time{}); err == nil {
		t.Fatal("expected error saat now kosong")
	}
}
