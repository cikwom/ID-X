package adminauth

import "golang.org/x/crypto/argon2"

func dummyPasswordWork(password string) {
	// Match the Argon2id work factor for unknown email addresses.
	_ = argon2.IDKey([]byte(password), []byte("id-x-dummy-login-salt"), argonTime, argonMemory, argonThreads, argonKeyLen)
}
