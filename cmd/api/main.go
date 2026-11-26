package main

import (
	"flag"
	"log"

	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/module/api"
	"github.com/kar1hsu/backplane/internal/server"
)

func main() {
	cfgFile := flag.String("config", "", "config file path")
	flag.Parse()
	if err := run(*cfgFile); err != nil {
		log.Fatal(err)
	}
}

func run(cfgFile string) error {
	if err := app.Init(cfgFile, app.ServiceAPI); err != nil {
		return err
	}
	defer app.Close()
	return server.Serve(app.Cfg.Server.Port, server.NewRouter(api.New()))
}
