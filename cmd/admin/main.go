package main

import (
	"flag"
	"log"

	"github.com/kar1hsu/backplane"
	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/module/admin"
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
	if err := app.Init(cfgFile, app.ServiceAdmin); err != nil {
		return err
	}
	defer app.Close()
	return server.Serve(app.Cfg.Server.AdminPort, server.NewAdminRouter(backplane.AdminDist, admin.New()))
}
