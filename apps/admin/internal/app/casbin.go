package app

import (
	"fmt"

	"github.com/casbin/casbin/v2"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"gorm.io/gorm"
)

// newEnforcer creates the synchronized enforcer shared by request middleware
// and role policy writes. The plain enforcer's maps are unsafe for concurrent use.
func newEnforcer(db *gorm.DB, modelPath string) (*casbin.SyncedEnforcer, error) {
	// TurnOffAutoMigrate modifies its argument, so keep the shared DB unchanged.
	db = db.Session(&gorm.Session{})
	gormadapter.TurnOffAutoMigrate(db)
	adapter, err := gormadapter.NewAdapterByDB(db)
	if err != nil {
		return nil, fmt.Errorf("create casbin adapter failed: %w", err)
	}

	enforcer, err := casbin.NewSyncedEnforcer(modelPath, adapter)
	if err != nil {
		return nil, fmt.Errorf("create casbin enforcer failed: %w", err)
	}

	return enforcer, nil
}
