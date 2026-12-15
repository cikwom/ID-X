package adminauth

import "testing"

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("a-long-admin-password-123")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(hash, "a-long-admin-password-123") {
		t.Fatal("expected password to verify")
	}
	if VerifyPassword(hash, "wrong-password-123") {
		t.Fatal("wrong password verified")
	}
}

func TestPasswordPolicy(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected short password to be rejected")
	}
	if VerifyPassword("not-a-valid-hash", "anything") {
		t.Fatal("malformed hash verified")
	}
}
