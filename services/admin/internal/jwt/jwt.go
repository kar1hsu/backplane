package jwt

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Config struct {
	Secret string `mapstructure:"secret"`
	Expire int64  `mapstructure:"expire"`
	Issuer string `mapstructure:"issuer"`
}

const (
	defaultJWTSecret = "backplane-jwt-secret-key-change-in-production"
	minJWTSecretLen  = 32
)

// ValidateSecret checks the HS256 secret before signing or accepting tokens.
func (cfg Config) ValidateSecret() error {
	secret := strings.TrimSpace(cfg.Secret)
	if secret == "" {
		return fmt.Errorf("jwt.secret is required; generate one with `openssl rand -hex 32` (or set JWT_SECRET)")
	}
	if secret == defaultJWTSecret {
		return fmt.Errorf("jwt.secret must not be the default placeholder; generate one with `openssl rand -hex 32`")
	}
	if len(secret) < minJWTSecretLen {
		return fmt.Errorf("jwt.secret must be at least %d bytes", minJWTSecretLen)
	}
	return nil
}

type Tokens struct {
	cfg Config
}

func New(cfg Config) *Tokens {
	return &Tokens{cfg: cfg}
}

// Claims identifies the session only. Roles are deliberately not embedded:
// AdminAuth loads the user's enabled roles from the DB on every request, so a
// role change, disabled role or deleted role takes effect immediately and a
// token can never carry more authority than the DB grants.
type Claims struct {
	UserID       uint   `json:"user_id"`
	Username     string `json:"username"`
	TokenVersion int    `json:"token_version"`
	jwt.RegisteredClaims
}

func (tokens *Tokens) GenerateToken(userID uint, username string, tokenVersion int) (string, error) {
	cfg := tokens.cfg
	if err := cfg.ValidateSecret(); err != nil {
		return "", err
	}
	claims := Claims{
		UserID:       userID,
		Username:     username,
		TokenVersion: tokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(cfg.Expire) * time.Second)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    cfg.Issuer,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(cfg.Secret))
}

func (tokens *Tokens) ParseToken(tokenString string) (*Claims, error) {
	if err := tokens.cfg.ValidateSecret(); err != nil {
		return nil, err
	}
	opts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithExpirationRequired(),
		// Reject non-canonical base64. Otherwise the unused low bits of the
		// last signature character can be flipped and the token still
		// verifies, which slips past the logout blacklist keyed by token text.
		jwt.WithStrictDecoding(),
	}
	if issuer := tokens.cfg.Issuer; issuer != "" {
		opts = append(opts, jwt.WithIssuer(issuer))
	}

	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(tokens.cfg.Secret), nil
	}, opts...)
	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}
	return nil, errors.New("invalid token")
}
