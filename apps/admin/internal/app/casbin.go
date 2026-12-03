package app

import (
	"fmt"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	adminconfig "github.com/kar1hsu/backplane/apps/admin/config"
	"gorm.io/gorm"
)

// newEnforcer creates the synchronized enforcer shared by request middleware
// and role policy writes. The plain enforcer's maps are unsafe for concurrent use.
func newEnforcer(db *gorm.DB, modelPath string) (*casbin.SyncedEnforcer, error) {
	var policyModel model.Model
	var err error
	if modelPath == "" {
		policyModel, err = model.NewModelFromString(adminconfig.RBACModel)
	} else {
		policyModel, err = model.NewModelFromFile(modelPath)
	}
	if err != nil {
		return nil, fmt.Errorf("load casbin model failed: %w", err)
	}
	// TurnOffAutoMigrate modifies its argument, so keep the shared DB unchanged.
	db = db.Session(&gorm.Session{})
	gormadapter.TurnOffAutoMigrate(db)
	adapter, err := gormadapter.NewAdapterByDB(db)
	if err != nil {
		return nil, fmt.Errorf("create casbin adapter failed: %w", err)
	}

	enforcer, err := casbin.NewSyncedEnforcer(policyModel, adapter)
	if err != nil {
		return nil, fmt.Errorf("create casbin enforcer failed: %w", err)
	}

	return enforcer, nil
}
