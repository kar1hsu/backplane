package migration

import (
	_ "embed"
	"fmt"
	"io"

	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/password"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

//go:embed sql/common/bootstrap/administrator.sql
var bootstrapAdministratorSQL string

//go:embed sql/common/bootstrap/settings.sql
var bootstrapSettingsSQL string

//go:embed sql/common/bootstrap/rbac.sql
var bootstrapRBACSQL string

//go:embed sql/postgres/bootstrap/sequences.sql
var bootstrapSequencesSQL string

// The administrator, settings and RBAC resources commit together on first install.
func seedData(db *gorm.DB, log *zap.SugaredLogger, passwordOutput io.Writer, adminPassword string) error {
	var count int64
	if err := db.Unscoped().Model(&model.SysRole{}).Where("code = ?", model.SuperAdminRoleCode).Count(&count).Error; err != nil {
		return fmt.Errorf("check existing admin role: %w", err)
	}
	if count > 0 {
		return nil
	}

	log.Info("seeding initial data...")

	generated := adminPassword == ""
	if generated {
		var err error
		if adminPassword, err = password.Random(16); err != nil {
			return fmt.Errorf("generate admin password: %w", err)
		}
	}

	hashed, err := password.Hash(adminPassword)
	if err != nil {
		return fmt.Errorf("hash initial admin password: %w", err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(bootstrapAdministratorSQL, hashed).Error; err != nil {
			return fmt.Errorf("bootstrap administrator: %w", err)
		}
		if err := executeSQLFile(tx, bootstrapSettingsSQL); err != nil {
			return fmt.Errorf("bootstrap settings: %w", err)
		}
		if err := executeSQLFile(tx, bootstrapRBACSQL); err != nil {
			return fmt.Errorf("bootstrap RBAC: %w", err)
		}
		if tx.Name() == "postgres" {
			return executeSQLFile(tx, bootstrapSequencesSQL)
		}
		return nil
	}); err != nil {
		return err
	}

	if generated {
		_, _ = fmt.Fprintf(passwordOutput,
			"\n========================================\n"+
				"已创建超级管理员 admin，初始密码：%s\n"+
				"仅显示这一次，请登录后立即修改。\n"+
				"========================================\n\n", adminPassword)
		log.Warn("已创建超级管理员 admin，随机初始密码已打印到标准输出，请登录后立即修改")
	} else {
		log.Warn("已创建超级管理员 admin（密码来自 seed.admin_password），请登录后立即修改")
	}
	log.Info("seed data completed")
	return nil
}
