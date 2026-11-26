package password

import "testing"

func TestPasswordHashAndCheck(t *testing.T) {
	const password = "correct horse battery staple"

	hash, err := Hash(password)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	if hash == password {
		t.Fatal("password hash must not contain the plain password")
	}
	if !Check(password, hash) {
		t.Fatal("Check() rejected the correct password")
	}
	if Check("wrong password", hash) {
		t.Fatal("Check() accepted an incorrect password")
	}

	secondHash, err := Hash(password)
	if err != nil {
		t.Fatalf("second Hash() error = %v", err)
	}
	if secondHash == hash {
		t.Fatal("bcrypt hashes should use distinct salts")
	}
}
