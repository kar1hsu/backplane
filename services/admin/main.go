package main

import (
	"flag"
	"log"

	"github.com/kar1hsu/backplane/internal/server"
	"github.com/kar1hsu/backplane/services/admin/internal/app"
	"github.com/kar1hsu/backplane/services/admin/internal/router"
)

func main() {
	cfgFile := flag.String("config", "", "config file path")
	flag.Parse()
	if err := run(*cfgFile); err != nil {
		log.Fatal(err)
	}
}

func run(cfgFile string) error {
	cfg, err := app.LoadConfig(cfgFile)
	if err != nil {
		return err
	}
	if err := app.Init(cfg); err != nil {
		return err
	}
	defer app.Close()
	return server.Serve(cfg.Port, router.New())
}
