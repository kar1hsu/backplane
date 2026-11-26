package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/kar1hsu/backplane/services/admin/internal/app"
)

func main() {
	cfgFile := flag.String("config", "", "config file path")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, *cfgFile); err != nil {
		log.Fatal(err)
	}
}
