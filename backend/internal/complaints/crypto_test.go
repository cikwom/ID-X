package complaints

import (
	"bytes"
	"testing"
)

func TestCipherRoundTripAndFieldBinding(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 32)
	cipher, err := NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}

	encrypted, err := cipher.Encrypt("complaint-1", "narrative", "private encounter narrative")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encrypted, []byte("private encounter narrative")) {
		t.Fatal("ciphertext must not contain the plaintext")
	}

	plain, err := cipher.Decrypt("complaint-1", "narrative", encrypted)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "private encounter narrative" {
		t.Fatalf("unexpected plaintext after decrypt: %q", plain)
	}
	if _, err := cipher.Decrypt("complaint-2", "narrative", encrypted); err == nil {
		t.Fatal("ciphertext must not decrypt for another complaint ID")
	}
	if _, err := cipher.Decrypt("complaint-1", "reporter_contact", encrypted); err == nil {
		t.Fatal("ciphertext must not decrypt under another field name")
	}
}

func TestCipherRejectsInvalidKeyAndTampering(t *testing.T) {
	if _, err := NewCipher([]byte("too-short")); err == nil {
		t.Fatal("expected invalid key length to be rejected")
	}
	cipher, err := NewCipher(bytes.Repeat([]byte{0x24}, 32))
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := cipher.Encrypt("complaint-1", "narrative", "private")
	if err != nil {
		t.Fatal(err)
	}
	encrypted[len(encrypted)-1] ^= 0xff
	if _, err := cipher.Decrypt("complaint-1", "narrative", encrypted); err == nil {
		t.Fatal("tampered ciphertext must fail authentication")
	}
}
