package password

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	encoded, err := Hash("secret-password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != algorithm || parts[1] != "210000" {
		t.Fatalf("encoded = %q", encoded)
	}
	if !Verify(encoded, "secret-password") {
		t.Fatal("verify correct password failed")
	}
	if Verify(encoded, "secret-passworD") {
		t.Fatal("verify accepted wrong password")
	}

	other, err := Hash("secret-password")
	if err != nil {
		t.Fatalf("hash again: %v", err)
	}
	if other == encoded {
		t.Fatal("hash reused salt")
	}
	if !Verify(other, "secret-password") {
		t.Fatal("verify second hash failed")
	}
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	cases := []string{
		"",
		"plain",
		"pbkdf2-sha256$210000$c2FsdA",
		"md5$1$c2FsdA$a2V5",
		"pbkdf2-sha256$0$c2FsdA$a2V5",
		"pbkdf2-sha256$-1$c2FsdA$a2V5",
		"pbkdf2-sha256$abc$c2FsdA$a2V5",
		"pbkdf2-sha256$1000001$c2FsdA$a2V5",
		"pbkdf2-sha256$1$!!!$a2V5",
		"pbkdf2-sha256$1$$a2V5",
		"pbkdf2-sha256$1$c2FsdA$",
	}
	for _, encoded := range cases {
		if Verify(encoded, "secret-password") {
			t.Fatalf("verify accepted malformed hash %q", encoded)
		}
	}
}

func TestVerifyAcceptsLowRoundHash(t *testing.T) {
	salt := []byte("0123456789abcdef")
	key := derive([]byte("pw"), salt, 1, keyLength)
	encoded := "pbkdf2-sha256$1$" +
		base64.RawStdEncoding.EncodeToString(salt) + "$" +
		base64.RawStdEncoding.EncodeToString(key)
	if !Verify(encoded, "pw") {
		t.Fatal("verify rejected valid low-round hash")
	}
	if Verify(encoded, "PW") {
		t.Fatal("verify accepted wrong password")
	}
}
