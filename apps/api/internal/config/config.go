package config

import (
	"fmt"

	"github.com/kar1hsu/backplane/apps/api/internal/storage"
	commonconfig "github.com/kar1hsu/backplane/internal/config"
	"github.com/spf13/viper"
)

type Config struct {
	commonconfig.Config `mapstructure:",squash"`
	Port                int           `mapstructure:"-"`
	CORSOrigins         []string      `mapstructure:"-"`
	UploadEnabled       bool          `mapstructure:"-"`
	Storage             StorageConfig `mapstructure:"storage"`
}

type StorageConfig struct {
	Directory    string            `mapstructure:"directory"`
	PublicURL    string            `mapstructure:"public_url"`
	MaxSize      int64             `mapstructure:"max_size"`
	AllowedTypes map[string]string `mapstructure:"allowed_types"`
}

func Load(file string) (Config, error) {
	v, err := commonconfig.Read(file, setDefaults)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal API config: %w", err)
	}
	if err := v.UnmarshalKey("server.port", &cfg.Port); err != nil {
		return Config{}, fmt.Errorf("decode server.port: %w", err)
	}
	switch v.Get("api.upload.enabled") {
	case true, "true":
		cfg.UploadEnabled = true
	case false, "false":
	default:
		return Config{}, fmt.Errorf("api.upload.enabled must be true or false")
	}
	if err := cfg.Server.Validate(); err != nil {
		return Config{}, err
	}
	cfg.CORSOrigins, err = commonconfig.ReadCORSOrigins(v, "api.cors.allow_origins")
	if err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("server.port", 8080)
	v.SetDefault("api.upload.enabled", false)
	v.SetDefault("storage.directory", "storage/uploads")
	v.SetDefault("storage.public_url", "/uploads")
	v.SetDefault("storage.max_size", 10)
	v.SetDefault("storage.allowed_types", map[string]string{
		"jpg":  "image/jpeg",
		"jpeg": "image/jpeg",
		"png":  "image/png",
		"gif":  "image/gif",
		"webp": "image/webp",
	})
}

func (cfg StorageConfig) LocalConfig() storage.LocalConfig {
	const bytesPerMegabyte int64 = 1024 * 1024
	return storage.LocalConfig{
		Directory:    cfg.Directory,
		PublicURL:    cfg.PublicURL,
		MaxBytes:     cfg.MaxSize * bytesPerMegabyte,
		AllowedTypes: cfg.AllowedTypes,
	}
}
