package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/kar1hsu/backplane/apps/migrate/internal/migration"
)

func main() {
	cfgFile := flag.String("config", "", "config file path")
	status := flag.Bool("status", false, "check schema versions and checksums without writing to the database")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	run := migration.Run
	if *status {
		run = migration.Status
	}
	if err := run(*cfgFile); err != nil {
		fmt.Fprintf(os.Stderr, "migration failed: %v\n", err)
		os.Exit(1)
	}
}
