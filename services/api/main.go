package main

import (
	"flag"
	"fmt"
	"log"

	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/server"
	"github.com/kar1hsu/backplane/services/api/internal/config"
	"github.com/kar1hsu/backplane/services/api/internal/router"
	"github.com/kar1hsu/backplane/services/api/internal/storage"
)

func main() {
	cfgFile := flag.String("config", "", "config file path")
	flag.Parse()
	if err := run(*cfgFile); err != nil {
		log.Fatal(err)
	}
}

func run(cfgFile string) error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return err
	}
	if err := app.Init(cfg.Config); err != nil {
		return err
	}
	defer app.Close()

	uploadConfig := cfg.Storage.LocalConfig()
	uploader, err := storage.NewLocal(uploadConfig)
	if err != nil {
		return fmt.Errorf("init storage: %w", err)
	}
	app.Log.Infof("storage initialized at %s", uploadConfig.Directory)
	return server.Serve(cfg.Port, router.New(uploader, uploadConfig.MaxBytes))
}
