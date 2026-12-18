package adminauth

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestTOTPVerification(t *testing.T) {
	secret, err := generateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0).UTC()
	step := uint64(now.Unix() / totpPeriodSeconds)
	code, err := totpCode(secret, step)
	if err != nil {
		t.Fatal(err)
	}
	verifiedStep, ok := verifyTOTP(secret, code, now)
	if !ok || verifiedStep != step {
		t.Fatal("expected current TOTP code to verify")
	}
	if _, ok := verifyTOTP(secret, "00000x", now); ok {
		t.Fatal("malformed TOTP code verified")
	}
	if _, ok := verifyTOTP(secret, "000000", now); ok {
		t.Fatal("incorrect TOTP code verified")
	}
}

func TestMFACipherBindsCiphertextToAdministrator(t *testing.T) {
	key := bytes.Repeat([]byte{0x5a}, 32)
	cipher, err := newMFACipher(key)
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := cipher.encrypt("admin-user-1", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := cipher.decrypt("admin-user-1", encrypted)
	if err != nil || plain != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("MFA secret round trip failed: %q, %v", plain, err)
	}
	if _, err := cipher.decrypt("admin-user-2", encrypted); err == nil {
		t.Fatal("ciphertext was accepted for a different administrator")
	}
}

func TestRecoveryCodesAreHighEntropyAndHashed(t *testing.T) {
	codes, hashes, err := generateRecoveryCodes(recoveryCodeCount)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != recoveryCodeCount || len(hashes) != recoveryCodeCount {
		t.Fatalf("expected %d recovery codes, got %d and %d", recoveryCodeCount, len(codes), len(hashes))
	}
	digest, ok := hashRecoveryCode(codes[0])
	if !ok || !bytes.Equal(digest, hashes[0]) {
		t.Fatal("formatted recovery code did not produce its stored digest")
	}
	if _, ok := hashRecoveryCode(strings.ToLower(codes[0])); !ok {
		t.Fatal("lowercase recovery code should normalise")
	}
	if _, ok := hashRecoveryCode("short"); ok {
		t.Fatal("short recovery code was accepted")
	}
}

func TestTOTPProvisioningURI(t *testing.T) {
	uri := totpProvisioningURI("ABCDEF123456", "admin@example.test")
	for _, expected := range []string{"otpauth://totp/", "secret=ABCDEF123456", "issuer=ID-X", "digits=6", "period=30"} {
		if !strings.Contains(uri, expected) {
			t.Fatalf("provisioning URI missing %q: %s", expected, uri)
		}
	}
}
