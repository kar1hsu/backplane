package app

import (
	"fmt"
	"strings"

	"github.com/kar1hsu/backplane/internal/app"
	"github.com/spf13/viper"
)

type Config struct {
	app.Config `mapstructure:",squash"`
	Port       int          `mapstructure:"-"`
	JWT        JWTConfig    `mapstructure:"jwt"`
	Casbin     CasbinConfig `mapstructure:"casbin"`
}

type JWTConfig struct {
	Secret string `mapstructure:"secret"`
	Expire int64  `mapstructure:"expire"`
	Issuer string `mapstructure:"issuer"`
}

type CasbinConfig struct {
	ModelPath string `mapstructure:"model_path"`
}

const (
	defaultJWTSecret = "backplane-jwt-secret-key-change-in-production"
	minJWTSecretLen  = 32
)

func LoadConfig(file string) (Config, error) {
	v, err := app.ReadConfig(file, func(v *viper.Viper) {
		v.SetDefault("server.admin_port", 8081)
		v.SetDefault("jwt.secret", "")
		v.SetDefault("jwt.expire", 7200)
		v.SetDefault("jwt.issuer", "")
		v.SetDefault("casbin.model_path", "config/rbac_model.conf")
	})
	if err != nil {
		return Config{}, fmt.Errorf("read admin config: %w", err)
	}
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal admin config: %w", err)
	}
	if err := v.UnmarshalKey("server.admin_port", &cfg.Port); err != nil {
		return Config{}, fmt.Errorf("unmarshal server.admin_port: %w", err)
	}
	if err := cfg.JWT.ValidateSecret(); err != nil {
		return Config{}, err
	}
	return cfg, cfg.Server.Validate()
}

// ValidateSecret checks the HS256 secret before signing or accepting tokens.
func (cfg JWTConfig) ValidateSecret() error {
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
