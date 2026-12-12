package migration

import (
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"gorm.io/gorm"
)

//go:embed sql/history.sql sql/*/schema/*.sql
var migrationSQL embed.FS

// The same database session owns the lock through schema and bootstrap.
// Both database servers release the lock on disconnect.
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

// The shared bootstrap scripts use standard double-quoted identifiers. Change only
// the pinned migrator session and restore its modes before releasing it.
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

const historyTable = "backplane_schema_migrations"

type appliedMigration struct {
	Version  int
	Name     string
	Checksum string
}

func applySQLMigrations(db *gorm.DB) error {
	return applyMigrationFiles(db, migrationSQL)
}

func migrationPaths(files fs.FS, dialect string) ([]string, error) {
	paths, err := fs.Glob(files, path.Join("sql", dialect, "schema", "*.sql"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no schema migrations for %s", dialect)
	}
	for i, filename := range paths {
		name, _, ok := strings.Cut(path.Base(filename), "_")
		if !ok || name != fmt.Sprintf("%04d", i+1) {
			return nil, fmt.Errorf("%s: expected ordered migration %04d_<name>.sql (duplicate or missing version)", filename, i+1)
		}
	}
	return paths, nil
}

func readMigration(files fs.FS, filename string, version int) (appliedMigration, string, error) {
	source, err := fs.ReadFile(files, filename)
	if err != nil {
		return appliedMigration{}, "", err
	}
	script := strings.ReplaceAll(string(source), "\r\n", "\n")
	return appliedMigration{version, path.Base(filename), fmt.Sprintf("%x", sha256.Sum256([]byte(script)))}, script, nil
}

func readHistory(db *gorm.DB) ([]appliedMigration, error) {
	var applied []appliedMigration
	err := db.Table(historyTable).Select("version, name, checksum").Order("version").Find(&applied).Error
	return applied, err
}

func applyMigrationFiles(db *gorm.DB, files fs.FS) error {
	paths, err := migrationPaths(files, db.Name())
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
	applied, err := readHistory(db)
	if err != nil {
		return err
	}
	if len(applied) > len(paths) {
		return fmt.Errorf("database contains a newer schema migration than this binary")
	}
	for i, filename := range paths {
		migration, script, err := readMigration(files, filename, i+1)
		if err != nil {
			return err
		}
		if i < len(applied) {
			if applied[i] != migration {
				return fmt.Errorf("applied schema migration %d differs from %s", applied[i].Version, filename)
			}
			continue
		}
		apply := func(tx *gorm.DB) error {
			if err := executeSQLFile(tx, script); err != nil {
				return err
			}
			return tx.Exec("INSERT INTO backplane_schema_migrations (version, name, checksum) VALUES (?, ?, ?)",
				migration.Version, migration.Name, migration.Checksum).Error
		}
		// MySQL commits DDL implicitly. Each schema statement must be safe to
		// retry after interruption, including when the ledger write was missed.
		if db.Name() == "mysql" {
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
		if err := db.Exec(query).Error; err != nil {
			return fmt.Errorf("statement %d: %w", i+1, err)
		}
	}
	if !executed {
		return fmt.Errorf("empty migration")
	}
	return nil
}
