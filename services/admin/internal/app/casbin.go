package app

import (
	"fmt"

	"github.com/casbin/casbin/v2"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/kar1hsu/backplane/internal/app"
	"gorm.io/gorm"
)

// Enforcer is shared by every request (Enforce) and the role admin APIs
// (policy writes), so it must be the synchronized variant: the plain Enforcer
// mutates unguarded maps and concurrent use can crash the process.
var Enforcer *casbin.SyncedEnforcer

func initCasbin(modelPath string) error {
	// TurnOffAutoMigrate modifies its argument, so keep the shared DB unchanged.
	db := app.DB.Session(&gorm.Session{})
	gormadapter.TurnOffAutoMigrate(db)
	adapter, err := gormadapter.NewAdapterByDB(db)
	if err != nil {
		return fmt.Errorf("create casbin adapter failed: %w", err)
	}

	enforcer, err := casbin.NewSyncedEnforcer(modelPath, adapter)
	if err != nil {
		return fmt.Errorf("create casbin enforcer failed: %w", err)
	}

	Enforcer = enforcer
	return nil
}
