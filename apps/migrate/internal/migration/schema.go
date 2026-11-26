package migration

import (
	"fmt"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
)

// autoMigrate creates or updates the schema for every model.
func autoMigrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&model.SysUser{},
		&model.SysRole{},
		&model.SysMenu{},
		&model.SysAPI{},
		&model.SysConfig{},
		&model.SysOperationLog{},
	); err != nil {
		return err
	}
	// Use the adapter's migration to retain the policy table and unique index.
	if _, err := gormadapter.NewAdapterByDB(db); err != nil {
		return fmt.Errorf("migrate casbin rules: %w", err)
	}
	return nil
}
