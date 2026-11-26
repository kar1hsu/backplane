package jwt

import (
	"strings"
	"testing"
	"time"
)

func TestGenerateAndParseToken(t *testing.T) {
	tokens := New(testJWTConfig(120))

	token, err := tokens.GenerateToken(42, "alice", 3)
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}

	claims, err := tokens.ParseToken(token)
	if err != nil {
		t.Fatalf("ParseToken() error = %v", err)
	}
	if claims.UserID != 42 || claims.Username != "alice" || claims.TokenVersion != 3 {
		t.Fatalf("claims = %+v", claims)
	}
	if claims.Issuer != "backplane-test" {
		t.Fatalf("issuer = %q", claims.Issuer)
	}
	if claims.ExpiresAt == nil || time.Until(claims.ExpiresAt.Time) <= 0 {
		t.Fatalf("expires_at = %v", claims.ExpiresAt)
	}
}

func TestParseTokenRejectsInvalidTokens(t *testing.T) {
	tokens := New(testJWTConfig(60))

	token, err := tokens.GenerateToken(1, "admin", 1)
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}
	tampered := token[:len(token)-1] + "x"
	if _, err := tokens.ParseToken(tampered); err == nil {
		t.Fatal("ParseToken() accepted a tampered token")
	}

	expired, err := New(testJWTConfig(-1)).GenerateToken(1, "admin", 1)
	if err != nil {
		t.Fatalf("GenerateToken() expired token error = %v", err)
	}
	if _, err := tokens.ParseToken(expired); err == nil {
		t.Fatal("ParseToken() accepted an expired token")
	}
}

// An HS256 signature is 32 bytes = 43 base64url chars, so the last char holds
// 2 unused bits. Lenient decoding accepts 3 other spellings of the same
// signature, which would bypass the logout blacklist keyed by token text.
func TestParseTokenRejectsNonCanonicalSignature(t *testing.T) {
	tokens := New(testJWTConfig(60))

	token, err := tokens.GenerateToken(1, "admin", 1)
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}

	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	for i := 0; i < len(alphabet); i++ {
		if alphabet[i] == token[len(token)-1] {
			continue
		}
		variant := token[:len(token)-1] + string(alphabet[i])
		if _, err := tokens.ParseToken(variant); err == nil {
			t.Fatalf("ParseToken() accepted non-canonical variant ending in %q", alphabet[i])
		}
	}
}

func TestParseTokenRejectsWrongIssuer(t *testing.T) {
	tokens := New(testJWTConfig(60))

	other := testJWTConfig(60)
	other.Issuer = "another-service"
	token, err := New(other).GenerateToken(1, "admin", 1)
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}
	if _, err := tokens.ParseToken(token); err == nil {
		t.Fatal("ParseToken() accepted a token from another issuer")
	}
}

func TestJWTRequiresConfiguredSecret(t *testing.T) {
	tokens := New(Config{})
	if _, err := tokens.GenerateToken(1, "admin", 1); err == nil {
		t.Fatal("signed a token without a configured key")
	}
	if _, err := tokens.ParseToken(""); err == nil || !strings.Contains(err.Error(), "jwt.secret") {
		t.Fatalf("expected missing signing key error, got %v", err)
	}
}

func testJWTConfig(expire int64) Config {
	return Config{Secret: strings.Repeat("s", 32), Expire: expire, Issuer: "backplane-test"}
}
