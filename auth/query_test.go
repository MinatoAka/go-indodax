package auth

import "testing"

func TestSignRFC4231TestCase2(t *testing.T) {
	// Known-answer vector dari RFC 4231 Test Case 2.
	key := "Jefe"
	data := "what do ya want for nothing?"

	const want256 = "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
	if got := SignSHA256(data, key); got != want256 {
		t.Fatalf("SignSHA256 = %s, want %s", got, want256)
	}

	const want512 = "164b7a7bfcf819e2e395fbe73b56e0a387bd64222e831fd610270cd7ea250554" +
		"9758bf75c05a994a6d034f65f8f0e6fdcaeab1a34d4a6b4b636e070a38bce737"
	if got := SignSHA512(data, key); got != want512 {
		t.Fatalf("SignSHA512 = %s, want %s", got, want512)
	}
}

func TestSignIsHexLowercase(t *testing.T) {
	got := SignSHA256("payload", "secret")
	if len(got) != 64 {
		t.Fatalf("panjang hash = %d, want 64", len(got))
	}
	for _, r := range got {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			t.Fatalf("karakter non-hex lowercase: %q", r)
		}
	}
}

func TestVerify(t *testing.T) {
	sig256 := SignSHA256("payload", "secret")
	if !VerifySHA256("payload", "secret", sig256) {
		t.Fatal("VerifySHA256 harus menerima signature yang benar")
	}
	if VerifySHA256("payload", "secret", sig256[:63]+"0") {
		t.Fatal("VerifySHA256 harus menolak signature yang salah")
	}

	sig512 := SignSHA512("payload", "secret")
	if !VerifySHA512("payload", "secret", sig512) {
		t.Fatal("VerifySHA512 harus menerima signature yang benar")
	}
	if VerifySHA512("payload lain", "secret", sig512) {
		t.Fatal("VerifySHA512 harus menolak payload yang berbeda")
	}
}

func TestBuildQuery(t *testing.T) {
	cases := []struct {
		name   string
		params map[string]string
		want   string
	}{
		{"nil", nil, ""},
		{"map kosong", map[string]string{}, ""},
		{"semua value kosong", map[string]string{"a": "", "b": ""}, ""},
		{"urut abjad", map[string]string{"symbol": "ethidr", "side": "buy", "empty": ""}, "side=buy&symbol=ethidr"},
		{"escape", map[string]string{"b": "x y", "a": "a+b", "c": "c/d", "e": "a,b"}, "a=a%2Bb&b=x+y&c=c%2Fd&e=a%2Cb"},
		{"huruf besar", map[string]string{"Z": "1", "a": "2", "A": "3"}, "A=3&Z=1&a=2"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := BuildQuery(tc.params); got != tc.want {
				t.Fatalf("BuildQuery = %q, want %q", got, tc.want)
			}
		})
	}
}
