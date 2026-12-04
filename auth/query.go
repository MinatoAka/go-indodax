package auth

import "net/url"

// BuildQuery mengubah parameter menjadi canonical query string: key diurutkan
// secara abjad dan value di-URL-encode. Ini syarat mutlak sebelum signing API
// Indodax, karena signature dihitung dari string yang sama dengan yang dikirim.
//
// Value kosong ("") dilewati, jadi jangan mengirim field kosong ke server
// kalau field itu ikut ditandatangani. Parameter nil menghasilkan string kosong.
func BuildQuery(params map[string]string) string {
	values := make(url.Values, len(params))
	for k, v := range params {
		if v != "" {
			values.Set(k, v)
		}
	}
	// url.Values.Encode sudah mengurutkan key, jadi tidak perlu sort manual.
	return values.Encode()
}
