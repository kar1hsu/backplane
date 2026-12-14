package repository

import (
	"context"
	"errors"

	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RoleRepo struct {
	sharedrepo.BaseRepo[model.SysRole]
}

func NewRoleRepo(db *gorm.DB) *RoleRepo {
	return &RoleRepo{BaseRepo: sharedrepo.NewBase[model.SysRole](db)}
}

// GetByID overrides the generic version to preload Menus.
func (d *RoleRepo) GetByID(ctx context.Context, id uint) (*model.SysRole, error) {
	return d.BaseRepo.GetByID(ctx, id, "Menus")
}

func (d *RoleRepo) LockWithMenus(ctx context.Context, id uint) (*model.SysRole, error) {
	var role model.SysRole
	err := d.DB(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Menus").First(&role, id).Error
	return &role, err
}

func (d *RoleRepo) GetByCode(ctx context.Context, code string) (*model.SysRole, error) {
	var role model.SysRole
	if err := d.DB(ctx).Where("code = ?", code).First(&role).Error; err != nil {
		return nil, err
	}
	return &role, nil
}

var ErrRoleChanged = errors.New("角色已被其他人修改，请重新加载后再试")

func (d *RoleRepo) UpdateAtRevision(ctx context.Context, id uint, revision int64, values map[string]any) error {
	return updateAtRevision(d.DB(ctx).Model(&model.SysRole{}), id, revision, values, ErrRoleChanged)
}

// Delete soft-deletes the role, clears its menu and user associations
// (sys_role_menu, sys_user_role), and mangles the code so the unique index is
// freed — letting the same code be reused later. The soft-deleted row is kept
// for audit.
func (d *RoleRepo) Delete(ctx context.Context, id uint) error {
	return d.Transaction(ctx, func(ctx context.Context) error {
		if err := d.DB(ctx).Model(&model.SysRole{}).Where("id = ?", id).
			Update("code", gorm.Expr("CONCAT('del#', id, '#', SUBSTR(code, 1, 40))")).Error; err != nil {
			return err
		}
		if err := d.DB(ctx).Exec("DELETE FROM sys_user_role WHERE sys_role_id = ?", id).Error; err != nil {
			return err
		}
		return d.DB(ctx).Select("Menus").Delete(&model.SysRole{ID: id}).Error
	})
}

// ListByMenuIDs returns the roles holding any of the given menus.
func (d *RoleRepo) ListByMenuIDs(ctx context.Context, menuIDs []uint) ([]model.SysRole, error) {
	var roles []model.SysRole
	if len(menuIDs) == 0 {
		return roles, nil
	}
	err := d.DB(ctx).
		Where("id IN (?)", d.DB(ctx).Table("sys_role_menu").Select("sys_role_id").Where("sys_menu_id IN ?", menuIDs)).
		Find(&roles).Error
	if err != nil {
		return nil, err
	}
	return roles, nil
}

func (d *RoleRepo) GetByIDs(ctx context.Context, ids []uint) ([]model.SysRole, error) {
	var roles []model.SysRole
	if len(ids) == 0 {
		return roles, nil
	}
	if err := d.DB(ctx).Where("id IN ?", ids).Find(&roles).Error; err != nil {
		return nil, err
	}
	return roles, nil
}

// GetMenuIDsByCodes returns the IDs of every menu granted to the enabled roles
// with the given codes.
func (d *RoleRepo) GetMenuIDsByCodes(ctx context.Context, codes []string) ([]uint, error) {
	var ids []uint
	if len(codes) == 0 {
		return ids, nil
	}
	err := d.DB(ctx).Table("sys_role_menu").
		Joins("JOIN sys_role ON sys_role.id = sys_role_menu.sys_role_id").
		Where("sys_role.code IN ? AND sys_role.status = ? AND sys_role.deleted_at IS NULL", codes, 1).
		Distinct().Pluck("sys_role_menu.sys_menu_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (d *RoleRepo) GetMenuIDsByUserID(ctx context.Context, userID uint) ([]uint, error) {
	var ids []uint
	err := d.DB(ctx).Table("sys_role_menu").
		Joins("JOIN sys_role ON sys_role.id = sys_role_menu.sys_role_id").
		Joins("JOIN sys_user_role ON sys_user_role.sys_role_id = sys_role.id").
		Where("sys_user_role.sys_user_id = ? AND sys_role.status = ? AND sys_role.deleted_at IS NULL", userID, 1).
		Distinct().Pluck("sys_role_menu.sys_menu_id", &ids).Error
	return ids, err
}

func (d *RoleRepo) ListAll(ctx context.Context) ([]model.SysRole, error) {
	var roles []model.SysRole
	if err := d.DB(ctx).Where("status = 1").Order("sort ASC").Find(&roles).Error; err != nil {
		return nil, err
	}
	return roles, nil
}

func (d *RoleRepo) SetMenus(ctx context.Context, roleID uint, menuIDs []uint) error {
	role := &model.SysRole{ID: roleID}
	var menus []model.SysMenu
	for _, id := range menuIDs {
		menus = append(menus, model.SysMenu{ID: id})
	}
	return d.DB(ctx).Model(role).Association("Menus").Replace(menus)
}

func (d *RoleRepo) GetMenusByRoleID(ctx context.Context, roleID uint) ([]model.SysMenu, error) {
	role := &model.SysRole{ID: roleID}
	var menus []model.SysMenu
	if err := d.DB(ctx).Model(role).Association("Menus").Find(&menus); err != nil {
		return nil, err
	}
	return menus, nil
}
