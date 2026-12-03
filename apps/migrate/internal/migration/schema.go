package migration

import (
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"

	"gorm.io/gorm"
)

//go:embed sql 0004_config_dictionaries.go
var migrationSQL embed.FS

// Data conversions that need lossless JSON decoding are versioned alongside
// SQL. Their complete source is embedded and checksummed by the same ledger.
var dataMigrations = map[string]func(*gorm.DB) error{
	"0004_config_dictionaries.go": migrateConfigDictionaries,
}

// The same database session owns the lock through schema, initial seed and
// versioned data migrations. Both database servers release it on disconnect.
func withMigrationLock(db *gorm.DB, run func(*gorm.DB) error) error {
	var acquire, release string
	switch db.Name() {
	case "mysql":
		const lock = "SHA2(CONCAT('backplane:migrate:', DATABASE()), 256)"
		acquire = "SELECT GET_LOCK(" + lock + ", 0)"
		release = "SELECT RELEASE_LOCK(" + lock + ")"
	case "postgres":
		const lock = "hashtext('backplane:migrate'), hashtext(current_schema())"
		acquire = "SELECT pg_try_advisory_lock(" + lock + ")"
		release = "SELECT pg_advisory_unlock(" + lock + ")"
	default:
		return run(db) // SQLite is used for isolated tests.
	}
	return db.Connection(func(conn *gorm.DB) (err error) {
		conn = conn.Session(&gorm.Session{NewDB: true})
		var locked bool
		if err := conn.Raw(acquire).Scan(&locked).Error; err != nil {
			return fmt.Errorf("acquire migration lock: %w", err)
		}
		if !locked {
			return fmt.Errorf("another migration is running on this database")
		}
		defer func() {
			unlockErr := conn.Exec(release).Error
			if err == nil && unlockErr != nil {
				err = fmt.Errorf("release migration lock: %w", unlockErr)
			}
		}()
		if conn.Name() == "mysql" {
			return withMySQLQuotedIdentifiers(conn, run)
		}
		return run(conn)
	})
}

// Common SQL uses standard double-quoted identifiers for the legacy columns
// "group" and "key". Change only the pinned migrator session, keeping its
// existing strict modes and restoring them before the connection is released.
func withMySQLQuotedIdentifiers(db *gorm.DB, run func(*gorm.DB) error) (err error) {
	var original string
	if err := db.Raw("SELECT @@SESSION.sql_mode").Scan(&original).Error; err != nil {
		return fmt.Errorf("read migration SQL mode: %w", err)
	}
	if slices.Contains(strings.Split(original, ","), "ANSI_QUOTES") {
		return run(db)
	}
	mode := strings.TrimPrefix(original+",ANSI_QUOTES", ",")
	if err := db.Exec("SET SESSION sql_mode = ?", mode).Error; err != nil {
		return fmt.Errorf("enable quoted SQL identifiers: %w", err)
	}
	defer func() {
		if restoreErr := db.Exec("SET SESSION sql_mode = ?", original).Error; restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("restore migration SQL mode: %w", restoreErr))
		}
	}()
	return run(db)
}

type appliedMigration struct {
	Version  int
	Name     string
	Checksum string
}

func (m appliedMigration) matches(version int, filename, checksum string) bool {
	if m.Version != version || m.Name != path.Base(filename) {
		return false
	}
	if m.Checksum == checksum {
		return true
	}
	// Pre-release installations may already have run these catalog scripts.
	// Only accept their exact original and corrected digests. Replaying the
	// scripts could overwrite administrator edits made since installation.
	switch filename {
	case "sql/common/data/0001_dictionary_apis.sql":
		return m.Checksum == "3d4423eb2b030340a86e50f9987406f06568f22daf8b308e0359d67053afd246" &&
			checksum == "88f6b37664eb2f87295959e0e411984611a27fd047335f590171f2a79db11888"
	case "sql/common/data/0002_dictionary_resources.sql":
		return m.Checksum == "73a9d2e1e3ee46015e9137fa49bcbf3beafd88d8151a42db9f2a1ebc6cd75421" &&
			checksum == "ffcbe66106b18a04fb2458fad6756d0b33854ef61f809e71ef4348aa98c1d64c"
	case "sql/common/data/0003_runtime_settings.sql":
		return m.Checksum == "333a08d6054ca854e9afc69ef554128ffbcc632d779805464a4b36f7eb93dabe" &&
			checksum == "ad87457fd02ae9c3ce96fd41c0e32f815adeb2573f2fbacde3526cda15a75b91"
	}
	return false
}

func applySQLMigrations(db *gorm.DB, stage string) error {
	return applyMigrationFiles(db, migrationSQL, stage)
}

// Common SQL shares the same version sequence as dialect-specific SQL.
func migrationPaths(files fs.FS, dialect, stage string) ([]string, error) {
	var paths []string
	for _, dir := range []string{"common", dialect} {
		matches, err := fs.Glob(files, path.Join("sql", dir, stage, "*.sql"))
		if err != nil {
			return nil, err
		}
		paths = append(paths, matches...)
	}
	if stage == "data" {
		matches, err := fs.Glob(files, "[0-9][0-9][0-9][0-9]_*.go")
		if err != nil {
			return nil, err
		}
		paths = append(paths, matches...)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no %s migrations for %s", stage, dialect)
	}
	sort.Slice(paths, func(i, j int) bool { return path.Base(paths[i]) < path.Base(paths[j]) })
	for i, filename := range paths {
		if !strings.HasPrefix(path.Base(filename), fmt.Sprintf("%04d_", i+1)) {
			return nil, fmt.Errorf("%s: expected ordered migration %04d_<name>.sql (duplicate or missing version)", filename, i+1)
		}
	}
	return paths, nil
}

func applyMigrationFiles(db *gorm.DB, files fs.FS, stage string) error {
	paths, err := migrationPaths(files, db.Name(), stage)
	if err != nil {
		return err
	}
	history, err := fs.ReadFile(files, "sql/history.sql")
	if err != nil {
		return err
	}
	if err := db.Exec(string(history)).Error; err != nil {
		return fmt.Errorf("initialize migration history: %w", err)
	}
	var applied []appliedMigration
	if err := db.Table("backplane_schema_migrations").Where("stage = ?", stage).Order("version").Find(&applied).Error; err != nil {
		return err
	}
	if len(applied) > len(paths) {
		return fmt.Errorf("database contains a newer %s migration than this binary", stage)
	}
	for i, filename := range paths {
		version := i + 1
		name := path.Base(filename)
		source, err := fs.ReadFile(files, filename)
		if err != nil {
			return err
		}
		script := strings.ReplaceAll(string(source), "\r\n", "\n")
		checksum := fmt.Sprintf("%x", sha256.Sum256([]byte(script)))
		if i < len(applied) {
			old := applied[i]
			if !old.matches(version, filename, checksum) {
				return fmt.Errorf("applied %s migration %d differs from %s", stage, old.Version, filename)
			}
			continue
		}
		apply := func(tx *gorm.DB) error {
			var err error
			if convert, ok := dataMigrations[filename]; ok {
				err = convert(tx)
			} else if strings.HasSuffix(filename, ".go") {
				err = fmt.Errorf("unregistered data migration %s", filename)
			} else {
				err = executeSQLFile(tx, script)
			}
			if err != nil {
				return err
			}
			return tx.Exec("INSERT INTO backplane_schema_migrations (stage, version, name, checksum) VALUES (?, ?, ?, ?)", stage, version, name, checksum).Error
		}
		// MySQL implicitly commits permanent table DDL. Its schema files use
		// idempotent CREATEs and catalog-guarded additions so retry can safely
		// replay every statement after interruption, including a missing ledger row.
		if db.Name() == "mysql" && stage == "schema" {
			err = apply(db)
		} else {
			err = db.Transaction(apply)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", filename, err)
		}
	}
	return nil
}

// A literal separator line keeps compound SQL and quoted semicolons intact.
// Each block goes to the driver separately (no multiStatements DSN option).
func executeSQLFile(db *gorm.DB, script string) error {
	blocks := strings.Split("\n"+script+"\n", "\n-- +statement\n")
	executed := false
	for i, block := range blocks {
		query := strings.TrimSpace(block)
		if query == "" {
			continue
		}
		executed = true
		header, rest, _ := strings.Cut(query, "\n")
		if strings.HasPrefix(header, "-- +if-missing ") {
			exists, err := migrationObjectExists(db, strings.Fields(header)[2:])
			if err != nil {
				return fmt.Errorf("statement %d: %w", i+1, err)
			}
			if exists {
				continue
			}
			query = rest
		}
		if err := db.Exec(query).Error; err != nil {
			return fmt.Errorf("statement %d: %w", i+1, err)
		}
	}
	if !executed {
		return fmt.Errorf("empty migration")
	}
	return nil
}

// +if-missing is used only where native ADD COLUMN / CREATE INDEX IF NOT
// EXISTS is unavailable. All identifiers come from the embedded SQL scripts.
func migrationObjectExists(db *gorm.DB, fields []string) (bool, error) {
	if len(fields) != 3 {
		return false, fmt.Errorf("expected -- +if-missing column|index|constraint table name")
	}
	var query string
	switch {
	case db.Name() == "mysql" && fields[0] == "column":
		query = "SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?)"
	case db.Name() == "mysql" && fields[0] == "index":
		query = "SELECT EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?)"
	case db.Name() == "mysql" && fields[0] == "constraint":
		query = "SELECT EXISTS (SELECT 1 FROM information_schema.table_constraints WHERE constraint_schema = DATABASE() AND table_name = ? AND constraint_name = ?)"
	case db.Name() == "postgres" && fields[0] == "constraint":
		query = "SELECT EXISTS (SELECT 1 FROM information_schema.table_constraints WHERE constraint_schema = current_schema() AND table_name = ? AND constraint_name = ?)"
	case db.Name() == "sqlite" && fields[0] == "column":
		query = "SELECT EXISTS (SELECT 1 FROM pragma_table_info(?) WHERE name = ?)"
	default:
		return false, fmt.Errorf("unsupported %s guard on %s", fields[0], db.Name())
	}
	var found bool
	err := db.Raw(query, fields[1], fields[2]).Scan(&found).Error
	return found, err
}
