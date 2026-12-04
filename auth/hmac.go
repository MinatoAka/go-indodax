// Package auth berisi helper kriptografi dan canonical query string untuk
// menandatangani request API Indodax.
//
// Semua fungsi di package ini hanya memakai standard library dan tidak
// menyimpan state, jadi aman dipanggil bersamaan dari banyak goroutine.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
)

// SignSHA256 menghasilkan signature HMAC-SHA256 dalam bentuk hex lowercase.
//
// Perhatikan urutan argumen: payload dulu, baru secret. Ini mengikuti API
// hmacgo v1.x supaya migrasi dari library lama tidak mengubah hasil.
func SignSHA256(payload, secret string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(payload))
	return hex.EncodeToString(h.Sum(nil))
}

// SignSHA512 menghasilkan signature HMAC-SHA512 dalam bentuk hex lowercase.
func SignSHA512(payload, secret string) string {
	h := hmac.New(sha512.New, []byte(secret))
	h.Write([]byte(payload))
	return hex.EncodeToString(h.Sum(nil))
}

// VerifySHA256 membandingkan signature dengan hasil SignSHA256 memakai
// perbandingan constant-time. Cocok untuk memvalidasi callback/webhook.
func VerifySHA256(payload, secret, signature string) bool {
	want := SignSHA256(payload, secret)
	return hmac.Equal([]byte(want), []byte(signature))
}

// VerifySHA512 membandingkan signature dengan hasil SignSHA512 memakai
// perbandingan constant-time.
func VerifySHA512(payload, secret, signature string) bool {
	want := SignSHA512(payload, secret)
	return hmac.Equal([]byte(want), []byte(signature))
}
