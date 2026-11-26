package app

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	Timezone string         `mapstructure:"timezone"`
	Server   ServerConfig   `mapstructure:"server"`
	Database DatabaseConfig `mapstructure:"database"`
	Redis    RedisConfig    `mapstructure:"redis"`
	JWT      JWTConfig      `mapstructure:"jwt"`
	Casbin   CasbinConfig   `mapstructure:"casbin"`
	Log      LogConfig      `mapstructure:"log"`
	Storage  StorageConfig  `mapstructure:"storage"`
	Task     TaskConfig     `mapstructure:"task"`
	Seed     SeedConfig     `mapstructure:"seed"`
}

// SeedConfig drives the one-time fresh-install seed.
type SeedConfig struct {
	// AdminPassword is the initial password of the built-in "admin" account.
	// Empty generates a random one and prints it once to stdout.
	AdminPassword string `mapstructure:"admin_password"`
}

// minSeedAdminPasswordLen is the minimum length of a configured seed password.
const minSeedAdminPasswordLen = 8

type TaskConfig struct {
	Concurrency int      `mapstructure:"concurrency"`
	Queues      []string `mapstructure:"queues"`
}

type ServerConfig struct {
	Port         int      `mapstructure:"port"`
	AdminPort    int      `mapstructure:"admin_port"`
	Mode         string   `mapstructure:"mode"`
	AllowOrigins []string `mapstructure:"allow_origins"`
	// TrustedProxies lists the reverse proxies (IP or CIDR) whose
	// X-Forwarded-For / X-Real-IP headers are honored. Empty trusts none.
	TrustedProxies []string `mapstructure:"trusted_proxies"`
}

type DatabaseConfig struct {
	Driver       string `mapstructure:"driver"`
	Host         string `mapstructure:"host"`
	Port         int    `mapstructure:"port"`
	Username     string `mapstructure:"username"`
	Password     string `mapstructure:"password"`
	DBName       string `mapstructure:"dbname"`
	Charset      string `mapstructure:"charset"`
	MaxIdleConns int    `mapstructure:"max_idle_conns"`
	MaxOpenConns int    `mapstructure:"max_open_conns"`
	LogLevel     string `mapstructure:"log_level"`
}

// DSN builds the database connection string. timezone (an IANA name like
// Asia/Shanghai) is applied to Postgres directly; MySQL uses loc=Local, which
// follows the process-wide time.Local set by InitTimezone.
func (d *DatabaseConfig) DSN(timezone string) string {
	switch d.Driver {
	case "postgres":
		return fmt.Sprintf(
			"host=%s port=%d user=%s password=%s dbname=%s sslmode=disable TimeZone=%s",
			d.Host, d.Port, d.Username, d.Password, d.DBName, timezone,
		)
	default:
		return fmt.Sprintf(
			"%s:%s@tcp(%s:%d)/%s?charset=%s&parseTime=True&loc=Local",
			d.Username, d.Password, d.Host, d.Port, d.DBName, d.Charset,
		)
	}
}

type RedisConfig struct {
	Host      string `mapstructure:"host"`
	Port      int    `mapstructure:"port"`
	Password  string `mapstructure:"password"`
	DB        int    `mapstructure:"db"`
	KeyPrefix string `mapstructure:"key_prefix"`
}

func (r *RedisConfig) Addr() string {
	return fmt.Sprintf("%s:%d", r.Host, r.Port)
}

type JWTConfig struct {
	Secret string `mapstructure:"secret"`
	Expire int64  `mapstructure:"expire"`
	Issuer string `mapstructure:"issuer"`
}

type CasbinConfig struct {
	ModelPath string `mapstructure:"model_path"`
}

type LogConfig struct {
	Level      string `mapstructure:"level"`
	Format     string `mapstructure:"format"`
	Directory  string `mapstructure:"directory"`
	MaxSize    int    `mapstructure:"max_size"`
	MaxBackups int    `mapstructure:"max_backups"`
	MaxAge     int    `mapstructure:"max_age"`
}

type StorageConfig struct {
	Directory    string            `mapstructure:"directory"`
	PublicURL    string            `mapstructure:"public_url"`
	MaxSize      int64             `mapstructure:"max_size"`
	AllowedTypes map[string]string `mapstructure:"allowed_types"`
}

var Cfg Config

// defaultJWTSecret is the placeholder secret shipped in config.yaml.example.
// It must never be used in production.
const defaultJWTSecret = "backplane-jwt-secret-key-change-in-production"

func InitConfig(cfgFile string, service Service) error {
	v := viper.New()
	if cfgFile != "" {
		v.SetConfigFile(cfgFile)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath("./config")
		v.AddConfigPath(".")
	}

	setConfigDefaults(v)

	// Allow nested config keys to be overridden via env vars, e.g. the env var
	// DATABASE_HOST overrides database.host (used by deploy/docker-compose.yaml).
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return fmt.Errorf("read config failed: %w", err)
	}
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return fmt.Errorf("unmarshal config failed: %w", err)
	}
	if err := validateConfig(cfg, service); err != nil {
		return err
	}
	Cfg = cfg
	return nil
}

func setConfigDefaults(v *viper.Viper) {
	v.SetDefault("timezone", "Asia/Shanghai")
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.admin_port", 8081)
	v.SetDefault("server.mode", "debug")
	// Registered so SERVER_TRUSTED_PROXIES (comma-separated) can override it.
	v.SetDefault("server.trusted_proxies", []string{})
	v.SetDefault("database.max_idle_conns", 10)
	v.SetDefault("database.max_open_conns", 100)
	v.SetDefault("jwt.secret", "")
	v.SetDefault("jwt.expire", 7200)
	v.SetDefault("jwt.issuer", "")
	v.SetDefault("casbin.model_path", "config/rbac_model.conf")
	v.SetDefault("log.directory", "logs")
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
	v.SetDefault("task.concurrency", 10)
	// Registered so SEED_ADMIN_PASSWORD can be supplied by env alone.
	v.SetDefault("seed.admin_password", "")
}

// InitTimezone sets the process-wide time.Local from config so that every
// time.Now()/time.Local usage — logs, JWT, GORM timestamps, MySQL loc=Local,
// the asynq scheduler — shares one timezone. Call right after InitConfig.
func InitTimezone() error {
	loc, err := time.LoadLocation(Cfg.Timezone)
	if err != nil {
		return fmt.Errorf("load timezone %q: %w", Cfg.Timezone, err)
	}
	time.Local = loc
	return nil
}

// minJWTSecretLen is the minimum HS256 secret length accepted at startup.
const minJWTSecretLen = 32

func validateConfig(cfg Config, service Service) error {
	switch service {
	case ServiceAPI, ServiceAdmin, ServiceWorker, ServiceMigrate:
		if cfg.Database.Driver == "" {
			return fmt.Errorf("database.driver is required")
		}
		if cfg.Database.DBName == "" {
			return fmt.Errorf("database.dbname is required")
		}
	case ServiceScheduler:
	default:
		return fmt.Errorf("unknown service %q", service)
	}
	if service == ServiceAdmin {
		if err := cfg.JWT.ValidateSecret(); err != nil {
			return err
		}
	}
	if service == ServiceMigrate {
		if p := cfg.Seed.AdminPassword; p != "" && len(p) < minSeedAdminPasswordLen {
			return fmt.Errorf("seed.admin_password must be at least %d characters", minSeedAdminPasswordLen)
		}
	}
	if service == ServiceAPI || service == ServiceAdmin {
		for _, proxy := range cfg.Server.TrustedProxies {
			if net.ParseIP(proxy) != nil {
				continue
			}
			if _, _, err := net.ParseCIDR(proxy); err != nil {
				return fmt.Errorf("server.trusted_proxies: %q is not a valid IP or CIDR", proxy)
			}
		}
	}
	return nil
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
