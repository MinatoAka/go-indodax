package market

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestServerTimeSeconds(t *testing.T) {
	want := time.Date(2026, 12, 4, 10, 20, 30, 0, time.UTC)

	mux := http.NewServeMux()
	mux.HandleFunc(serverTimePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"timezone":    "UTC",
			"server_time": want.Unix(),
		})
	})

	client := newTestClient(t, mux)
	got, err := client.ServerTime(context.Background())
	if err != nil {
		t.Fatalf("ServerTime: %v", err)
	}
	if !got.Equal(want) {
		t.Fatalf("ServerTime = %s, want %s", got, want)
	}
}

func TestServerTimeMilliseconds(t *testing.T) {
	want := time.Date(2026, 12, 4, 10, 20, 30, 520*int(time.Millisecond), time.UTC)

	mux := http.NewServeMux()
	mux.HandleFunc(serverTimePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"timezone":    "UTC",
			"server_time": want.UnixMilli(),
		})
	})

	client := newTestClient(t, mux)
	got, err := client.ServerTime(context.Background())
	if err != nil {
		t.Fatalf("ServerTime: %v", err)
	}
	if !got.Equal(want) {
		t.Fatalf("ServerTime = %s, want %s", got, want)
	}
}

func TestServerTimeString(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(serverTimePath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"timezone":    "UTC",
			"server_time": time.Date(2026, 12, 4, 10, 20, 30, 0, time.UTC).Unix(),
		})
	})

	client := newTestClient(t, mux)
	got, err := client.ServerTimeString(context.Background())
	if err != nil {
		t.Fatalf("ServerTimeString: %v", err)
	}
	if want := "2026/12/04 10:20:30 UTC"; got != want {
		t.Fatalf("ServerTimeString = %q, want %q", got, want)
	}
}
