package main

import (
	"context"
	"flag"
	"log"
	"os/signal"
	"syscall"

	"github.com/kar1hsu/backplane/services/api/internal/app"
)

func main() {
	cfgFile := flag.String("config", "", "config file path")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, *cfgFile); err != nil {
		log.Fatal(err)
	}
}
