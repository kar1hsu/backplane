package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/kar1hsu/backplane/services/migrate/internal/migration"
)

func main() {
	cfgFile := flag.String("config", "", "config file path")
	flag.Parse()
	if err := migration.Run(*cfgFile); err != nil {
		fmt.Fprintf(os.Stderr, "migration failed: %v\n", err)
		os.Exit(1)
	}
}
