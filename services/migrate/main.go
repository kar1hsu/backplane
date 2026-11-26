package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/spf13/viper"
)

func main() {
	cfgFile := flag.String("config", "", "config file path")
	flag.Parse()
	if err := run(*cfgFile); err != nil {
		fmt.Fprintf(os.Stderr, "migration failed: %v\n", err)
		os.Exit(1)
	}
}

func run(cfgFile string) error {
	v, err := app.ReadConfig(cfgFile, func(v *viper.Viper) {
		v.SetDefault("seed.admin_password", "")
	})
	if err != nil {
		return err
	}
	var cfg app.Config
	if err := v.Unmarshal(&cfg); err != nil {
		return fmt.Errorf("decode migration config: %w", err)
	}
	adminPassword := v.GetString("seed.admin_password")
	if adminPassword != "" && len(adminPassword) < 8 {
		return fmt.Errorf("seed.admin_password must be at least 8 characters")
	}
	if err := app.Init(cfg); err != nil {
		return err
	}
	defer app.Close()

	if err := autoMigrate(); err != nil {
		return fmt.Errorf("migrate database schema: %w", err)
	}
	if err := seedData(adminPassword); err != nil {
		return fmt.Errorf("seed admin and RBAC data: %w", err)
	}
	if err := setting.Init(context.Background()); err != nil {
		return fmt.Errorf("init settings: %w", err)
	}
	app.Log.Info("migration completed")
	return nil
}
