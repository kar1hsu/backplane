package migration

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"

	"github.com/kar1hsu/backplane/internal/database"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Status checks the recorded schema migrations without taking the migration
// lock, creating the history table, or running bootstrap SQL.
func Status(cfgFile string) error {
	cfg, _, err := readConfig(cfgFile)
	if err != nil {
		return err
	}
	db, err := database.Open(cfg.Database, cfg.Timezone, cfg.Server.Mode, zap.NewNop().Sugar())
	if err != nil {
		return fmt.Errorf("init database: %w", err)
	}
	defer func() { _ = database.Close(db) }()
	return reportStatus(db, migrationSQL, os.Stdout)
}

func reportStatus(db *gorm.DB, files fs.FS, out io.Writer) error {
	paths, err := migrationPaths(files, db.Name())
	if err != nil {
		return err
	}
	// HasTable discards query errors, which would look like an empty database.
	tables, err := db.Migrator().GetTables()
	if err != nil {
		return fmt.Errorf("inspect migration history: %w", err)
	}
	var applied []appliedMigration
	if slices.Contains(tables, historyTable) {
		applied, err = readHistory(db)
		if err != nil {
			return fmt.Errorf("read migration history: %w", err)
		}
	}

	current := true
	printRow := func(m appliedMigration, state string) error {
		if state != "applied" {
			current = false
		}
		_, err := fmt.Fprintf(out, "%s\t%04d\t%s\t%s\n", db.Name(), m.Version, m.Name, state)
		return err
	}
	for i, filename := range paths {
		want, _, err := readMigration(files, filename, i+1)
		if err != nil {
			return err
		}
		// A gap before an already applied version is a mismatch. Only new
		// migrations at the end of the sequence can be applied normally.
		state := "mismatch"
		switch {
		case len(applied) == 0:
			state = "pending"
		case applied[0].Version < want.Version:
			return fmt.Errorf("invalid migration history version %d", applied[0].Version)
		case applied[0].Version == want.Version:
			if applied[0] == want {
				state = "applied"
			}
			applied = applied[1:]
		}
		if err := printRow(want, state); err != nil {
			return err
		}
	}
	for _, extra := range applied {
		if err := printRow(extra, "newer"); err != nil {
			return err
		}
	}
	if !current {
		return fmt.Errorf("schema migrations are not up to date")
	}
	return nil
}
