package repository

import (
	"context"
	"errors"
	"slices"

	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"gorm.io/gorm"
)

type MenuRepo struct {
	sharedrepo.BaseRepo[model.SysMenu]
}

func NewMenuRepo(db *gorm.DB) *MenuRepo {
	return &MenuRepo{BaseRepo: sharedrepo.NewBase[model.SysMenu](db)}
}

// GetByID overrides the generic version to preload APIs.
func (d *MenuRepo) GetByID(ctx context.Context, id uint) (*model.SysMenu, error) {
	return d.BaseRepo.GetByID(ctx, id, "APIs")
}

var ErrMenuChanged = errors.New("菜单已被其他人修改，请重新加载后再试")

func (d *MenuRepo) UpdateAtRevision(ctx context.Context, id uint, revision int64, values map[string]any) error {
	return updateAtRevision(d.DB(ctx).Model(&model.SysMenu{}), id, revision, values, ErrMenuChanged)
}

// Delete removes the menu with its API and role associations (sys_menu_api,
// sys_role_menu), so no role keeps a grant to a menu that no longer exists.
func (d *MenuRepo) Delete(ctx context.Context, id uint) error {
	return d.Transaction(ctx, func(ctx context.Context) error {
		if err := d.DB(ctx).Exec("DELETE FROM sys_role_menu WHERE sys_menu_id = ?", id).Error; err != nil {
			return err
		}
		return d.DB(ctx).Select("APIs").Delete(&model.SysMenu{ID: id}).Error
	})
}

// IDsByAPI returns the IDs of the menus bound to an API.
func (d *MenuRepo) IDsByAPI(ctx context.Context, apiID uint) ([]uint, error) {
	var ids []uint
	if err := d.DB(ctx).Table("sys_menu_api").Where("sys_api_id = ?", apiID).Pluck("sys_menu_id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (d *MenuRepo) ListAll(ctx context.Context) ([]model.SysMenu, error) {
	var menus []model.SysMenu
	if err := d.DB(ctx).Order("sort ASC, id ASC").Find(&menus).Error; err != nil {
		return nil, err
	}
	return menus, nil
}

func (d *MenuRepo) GetByIDs(ctx context.Context, ids []uint) ([]model.SysMenu, error) {
	var menus []model.SysMenu
	if err := d.DB(ctx).Preload("APIs").Where("id IN ?", ids).Order("sort ASC, id ASC").Find(&menus).Error; err != nil {
		return nil, err
	}
	return menus, nil
}

func (d *MenuRepo) PermissionsByIDs(ctx context.Context, ids []uint) ([]string, error) {
	permissions := []string{}
	if len(ids) == 0 {
		return permissions, nil
	}
	err := d.DB(ctx).Model(&model.SysMenu{}).
		Where("id IN ? AND status = ?", ids, 1).
		Order("sort ASC, id ASC").Pluck("permission", &permissions).Error
	return slices.DeleteFunc(permissions, func(permission string) bool { return permission == "" }), err
}

func (d *MenuRepo) SetAPIs(ctx context.Context, menuID uint, apiIDs []uint) error {
	menu := &model.SysMenu{ID: menuID}
	var apis []model.SysAPI
	for _, id := range apiIDs {
		apis = append(apis, model.SysAPI{ID: id})
	}
	return d.DB(ctx).Model(menu).Association("APIs").Replace(apis)
}

func (d *MenuRepo) HasChildren(ctx context.Context, id uint) (bool, error) {
	var count int64
	if err := d.DB(ctx).Model(&model.SysMenu{}).Where("parent_id = ?", id).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func BuildMenuTree(menus []model.SysMenu, parentID uint) []*model.SysMenu {
	tree := make([]*model.SysMenu, 0)
	for i := range menus {
		if menus[i].ParentID == parentID {
			node := &menus[i]
			node.Children = BuildMenuTree(menus, node.ID)
			tree = append(tree, node)
		}
	}
	return tree
}
