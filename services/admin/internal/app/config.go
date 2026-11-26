package app

import (
	"fmt"

	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/services/admin/internal/jwt"
	"github.com/spf13/viper"
)

type Config struct {
	config.Config `mapstructure:",squash"`
	Port          int          `mapstructure:"-"`
	CORSOrigins   []string     `mapstructure:"-"`
	JWT           jwt.Config   `mapstructure:"jwt"`
	Casbin        CasbinConfig `mapstructure:"casbin"`
}

type CasbinConfig struct {
	ModelPath string `mapstructure:"model_path"`
}

func LoadConfig(file string) (Config, error) {
	v, err := config.Read(file, func(v *viper.Viper) {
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
	if err := cfg.Server.Validate(); err != nil {
		return Config{}, err
	}
	cfg.CORSOrigins, err = config.ReadCORSOrigins(v, "admin.cors.allow_origins")
	if err != nil {
		return Config{}, err
	}
	return cfg, nil
}
