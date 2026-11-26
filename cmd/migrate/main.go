package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/pkg/setting"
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
	if err := app.Init(cfgFile, app.ServiceMigrate); err != nil {
		return err
	}
	defer app.Close()

	if err := app.AutoMigrate(); err != nil {
		return fmt.Errorf("migrate database schema: %w", err)
	}
	if err := app.SeedData(); err != nil {
		return fmt.Errorf("seed admin and RBAC data: %w", err)
	}
	if err := setting.Init(context.Background()); err != nil {
		return fmt.Errorf("init settings: %w", err)
	}
	app.Log.Info("migration completed")
	return nil
}
