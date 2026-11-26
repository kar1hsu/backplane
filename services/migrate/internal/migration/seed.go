package migration

import (
	"context"
	"fmt"
	"io"

	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/password"
	"github.com/kar1hsu/backplane/internal/setting"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// seedData populates the default super-admin plus the full RBAC tree — every
// built-in menu and API (user / role / menu / API management, operation log,
// system config) — and grants it all to the admin role.
//
// It is a one-shot, fresh-install seed: if the admin role already exists it
// returns immediately, so it's safe to retry the migration. The runtime
// config values (site.name, …) are seeded separately by seedSettings from the
// defaults registry, which also provides their fallback values.
func seedData(db *gorm.DB, log *zap.SugaredLogger, passwordOutput io.Writer, adminPassword string) error {
	var count int64
	if err := db.Model(&model.SysRole{}).Where("code = ?", model.SuperAdminRoleCode).Count(&count).Error; err != nil {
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

	if err := db.Transaction(func(tx *gorm.DB) error {
		apis := defaultAPIs()
		for i := range apis {
			if err := tx.Create(&apis[i]).Error; err != nil {
				return err
			}
		}

		adminRole := &model.SysRole{
			Name:   "超级管理员",
			Code:   model.SuperAdminRoleCode,
			Sort:   0,
			Status: 1,
			Remark: "超级管理员，拥有所有权限",
		}
		if err := tx.Create(adminRole).Error; err != nil {
			return err
		}

		hashed, err := password.Hash(adminPassword)
		if err != nil {
			return err
		}
		adminUser := &model.SysUser{
			Username: "admin",
			Password: hashed,
			Nickname: "管理员",
			Status:   1,
			Roles:    []model.SysRole{*adminRole},
		}
		if err := tx.Create(adminUser).Error; err != nil {
			return err
		}

		menus := defaultMenus(apis)
		for i := range menus {
			if err := tx.Create(&menus[i]).Error; err != nil {
				return err
			}
		}

		// Grant every built-in menu to the super-admin role.
		if err := tx.Model(adminRole).Association("Menus").Replace(menus); err != nil {
			return err
		}
		return syncSerialSequences(tx, "sys_api", "sys_menu")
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

// seedSettings fills missing keys without changing existing settings, including
// historical soft-deleted rows that still occupy their unique keys.
func seedSettings(ctx context.Context, db *gorm.DB, settingsCache *setting.Cache) error {
	defaults := setting.Defaults()
	if len(defaults) > 0 {
		conflict := clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoNothing: true}
		if err := db.WithContext(ctx).Clauses(conflict).Create(&defaults).Error; err != nil {
			return err
		}
	}
	return settingsCache.RefreshAll(ctx, db)
}

// syncSerialSequences moves PostgreSQL id sequences past the seeded rows. The
// seed inserts explicit IDs, which do not advance a sequence, so the next
// regular insert would otherwise collide with ID 1. Other drivers derive the
// next ID from the table and need nothing.
func syncSerialSequences(tx *gorm.DB, tables ...string) error {
	if tx.Name() != "postgres" {
		return nil
	}
	for _, table := range tables {
		sql := fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%[1]s', 'id'), (SELECT COALESCE(MAX(id), 1) FROM %[1]s))", table)
		if err := tx.Exec(sql).Error; err != nil {
			return fmt.Errorf("sync %s id sequence: %w", table, err)
		}
	}
	return nil
}
