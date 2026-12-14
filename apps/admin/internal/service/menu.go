package service

import (
	"context"
	"errors"
	"slices"

	"github.com/casbin/casbin/v2"

	"github.com/kar1hsu/backplane/apps/admin/internal/audit"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
)

type MenuService struct {
	menuRepo *repository.MenuRepo
	roleRepo *repository.RoleRepo
	apiRepo  *repository.ApiRepo
	userRepo *repository.UserRepo
	policies *PolicyService
}

func NewMenuService(menuRepo *repository.MenuRepo, roleRepo *repository.RoleRepo, apiRepo *repository.ApiRepo, userRepo *repository.UserRepo, policies *PolicyService) *MenuService {
	return &MenuService{
		menuRepo: menuRepo,
		roleRepo: roleRepo,
		apiRepo:  apiRepo,
		userRepo: userRepo,
		policies: policies,
	}
}

type CreateMenuRequest struct {
	ParentID   uint   `json:"parent_id"`
	Name       string `json:"name" binding:"required,max=64"`
	Path       string `json:"path"`
	Icon       string `json:"icon"`
	Sort       int    `json:"sort"`
	Type       int8   `json:"type" binding:"oneof=0 1 2"`
	Permission string `json:"permission"`
	Visible    *int8  `json:"visible" binding:"omitempty,oneof=0 1"` // nil = visible
	Status     *int8  `json:"status" binding:"omitempty,oneof=0 1"`  // nil = enabled
	APIIDs     []uint `json:"api_ids"`
}

// UpdateMenuRequest: nil fields are left unchanged; a non-nil empty string
// clears the field (e.g. removing an icon or permission).
type UpdateMenuRequest struct {
	Revision   int64   `json:"revision" binding:"gte=1"`
	ParentID   *uint   `json:"parent_id"`
	Name       *string `json:"name" binding:"omitempty,min=1,max=64"`
	Path       *string `json:"path"`
	Icon       *string `json:"icon"`
	Sort       *int    `json:"sort"`
	Type       *int8   `json:"type" binding:"omitempty,oneof=0 1 2"`
	Permission *string `json:"permission"`
	Visible    *int8   `json:"visible" binding:"omitempty,oneof=0 1"`
	Status     *int8   `json:"status" binding:"omitempty,oneof=0 1"`
	APIIDs     *[]uint `json:"api_ids"`
}

// Binding APIs to a menu decides which endpoints every role holding the menu
// may call, so only a super admin may set or change a menu's api_ids.
const menuAPIsForbiddenMsg = "只有超级管理员可以配置菜单关联的 API"

func (s *MenuService) Create(ctx context.Context, op Operator, req *CreateMenuRequest) error {
	if len(req.APIIDs) > 0 {
		if err := requireSuperAdmin(op, menuAPIsForbiddenMsg); err != nil {
			return err
		}
	}
	visible, status := int8(1), int8(1)
	if req.Visible != nil {
		visible = *req.Visible
	}
	if req.Status != nil {
		status = *req.Status
	}
	menu := &model.SysMenu{
		ParentID:   req.ParentID,
		Name:       req.Name,
		Path:       req.Path,
		Icon:       req.Icon,
		Sort:       req.Sort,
		Type:       req.Type,
		Permission: req.Permission,
		Visible:    visible,
		Status:     status,
	}
	return s.policies.mutate(ctx, func(ctx context.Context) (policyChange, error) {
		if err := s.validateParent(ctx, 0, req.ParentID); err != nil {
			return policyChange{}, err
		}
		apiIDs, err := s.checkAPIIDs(ctx, req.APIIDs)
		if err != nil {
			return policyChange{}, err
		}
		if err := s.menuRepo.Create(ctx, menu); err != nil {
			return policyChange{}, err
		}
		if visible == 0 || status == 0 {
			// Create skips zero values on columns with a default (visible and
			// status default to 1), so write the requested values explicitly.
			menu.Visible, menu.Status = visible, status
			if err := s.menuRepo.Update(ctx, menu, "visible", "status"); err != nil {
				return policyChange{}, err
			}
		}
		if len(apiIDs) > 0 {
			return policyChange{}, s.menuRepo.SetAPIs(ctx, menu.ID, apiIDs)
		}
		return policyChange{}, nil
	})
}

func (s *MenuService) GetByID(ctx context.Context, id uint) (*model.SysMenu, error) {
	return s.menuRepo.GetByID(ctx, id)
}

// Update edits a menu. When its APIs or status change, the Casbin rules of
// every role holding it are rebuilt so the change takes effect immediately.
func (s *MenuService) Update(ctx context.Context, op Operator, id uint, req *UpdateMenuRequest) error {
	return s.policies.mutate(ctx, func(ctx context.Context) (policyChange, error) {
		menu, err := s.menuRepo.GetByID(ctx, id)
		if err != nil {
			return policyChange{}, notFoundOr(err, "菜单不存在")
		}

		if menu.Revision != req.Revision {
			return policyChange{}, repository.ErrMenuChanged
		}
		var apiIDs []uint
		apisChanged := false
		if req.APIIDs != nil {
			currentIDs := make([]uint, 0, len(menu.APIs))
			for _, a := range menu.APIs {
				currentIDs = append(currentIDs, a.ID)
			}
			if apisChanged = !sameIDs(currentIDs, *req.APIIDs); apisChanged {
				audit.Add(ctx, "关联 API ID", currentIDs, *req.APIIDs)
				if err := requireSuperAdmin(op, menuAPIsForbiddenMsg); err != nil {
					return policyChange{}, err
				}
				if apiIDs, err = s.checkAPIIDs(ctx, *req.APIIDs); err != nil {
					return policyChange{}, err
				}
			}
		}
		values := make(map[string]any)
		if req.ParentID != nil && *req.ParentID != menu.ParentID {
			if err := s.validateParent(ctx, id, *req.ParentID); err != nil {
				return policyChange{}, err
			}
			values["parent_id"] = *req.ParentID
		}

		for column, value := range map[string]*string{
			"name": req.Name, "path": req.Path, "icon": req.Icon, "permission": req.Permission,
		} {
			if value != nil {
				values[column] = *value
			}
		}
		if req.Sort != nil {
			values["sort"] = *req.Sort
		}
		if req.Type != nil {
			if *req.Type == 2 && menu.Type != 2 {
				hasChildren, err := s.menuRepo.HasChildren(ctx, id)
				if err != nil {
					return policyChange{}, err
				}
				if hasChildren {
					return policyChange{}, errors.New("请先移走子项，再将菜单改为按钮")
				}
			}
			values["type"] = *req.Type
		}
		if req.Visible != nil {
			values["visible"] = *req.Visible
		}
		statusChanged := req.Status != nil && *req.Status != menu.Status
		if statusChanged {
			values["status"] = *req.Status
		}

		audit.Changed(ctx, "名称", menu.Name, req.Name)
		audit.Changed(ctx, "上级 ID", menu.ParentID, req.ParentID)
		audit.Changed(ctx, "路径", menu.Path, req.Path)
		audit.Changed(ctx, "图标", menu.Icon, req.Icon)
		audit.Changed(ctx, "权限标识", menu.Permission, req.Permission)
		audit.Changed(ctx, "菜单类型", menu.Type, req.Type)
		audit.Changed(ctx, "状态", menu.Status, req.Status)
		audit.Changed(ctx, "是否显示", menu.Visible, req.Visible)
		audit.Changed(ctx, "排序", menu.Sort, req.Sort)
		if err := s.menuRepo.UpdateAtRevision(ctx, id, req.Revision, values); err != nil {
			return policyChange{}, err
		}
		if apisChanged {
			if err := s.menuRepo.SetAPIs(ctx, id, apiIDs); err != nil {
				return policyChange{}, err
			}
		}
		permissionChanged := req.Permission != nil && *req.Permission != menu.Permission
		change := policyChange{clearPermissions: permissionChanged}
		if apisChanged || statusChanged {
			change.updateRules = func(enforcer *casbin.Enforcer) error {
				return s.policies.rebuildPoliciesForMenus(ctx, enforcer, []uint{id})
			}
			change.clearPermissions = true
		}
		return change, nil
	})
}

// Delete removes a leaf menu, revokes it from every role and rebuilds those
// roles' Casbin rules.
func (s *MenuService) Delete(ctx context.Context, id uint) error {
	return s.policies.update(ctx, func(ctx context.Context, enforcer *casbin.Enforcer) error {
		has, err := s.menuRepo.HasChildren(ctx, id)
		if err != nil {
			return err
		}
		if has {
			return errors.New("存在子菜单，无法删除")
		}
		roles, err := s.roleRepo.ListByMenuIDs(ctx, []uint{id})
		if err != nil {
			return err
		}
		if err := s.menuRepo.Delete(ctx, id); err != nil {
			return err
		}
		return s.policies.rebuildRolePolicies(ctx, enforcer, roles)
	})
}

// validateParent: the parent must be the root (0) or an existing directory or
// menu, and — when moving menu id — neither id itself nor one of its
// descendants, which would form a cycle and drop the subtree from every tree.
// id is 0 for a new menu.
func (s *MenuService) validateParent(ctx context.Context, id, parentID uint) error {
	if parentID == 0 {
		return nil
	}
	if parentID == id {
		return errors.New("上级菜单不能是自身")
	}
	menus, err := s.menuRepo.ListAll(ctx)
	if err != nil {
		return err
	}
	byID := make(map[uint]model.SysMenu, len(menus))
	for _, m := range menus {
		byID[m.ID] = m
	}
	parent, ok := byID[parentID]
	if !ok {
		return errors.New("上级菜单不存在")
	}
	if parent.Type == 2 {
		return errors.New("按钮不能作为上级菜单")
	}
	if id == 0 {
		return nil
	}
	seen := make(map[uint]bool)
	for cur := parentID; cur != 0 && !seen[cur]; cur = byID[cur].ParentID {
		if cur == id {
			return errors.New("上级菜单不能是自身的子菜单")
		}
		seen[cur] = true
	}
	return nil
}

// checkAPIIDs dedupes ids and rejects unknown ones, which Association.Replace
// would otherwise insert as blank API records.
func (s *MenuService) checkAPIIDs(ctx context.Context, ids []uint) ([]uint, error) {
	ids = uniqueIDs(ids)
	n, err := s.apiRepo.CountIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	if n != int64(len(ids)) {
		return nil, errors.New("API 不存在")
	}
	return ids, nil
}

func (s *MenuService) GetTree(ctx context.Context) ([]*model.SysMenu, error) {
	menus, err := s.menuRepo.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	return repository.BuildMenuTree(menus, 0), nil
}

func (s *MenuService) GetUserMenuTree(ctx context.Context, userID uint) ([]*model.SysMenu, error) {
	state, err := s.userRepo.GetAuthState(ctx, userID)
	if err != nil {
		return nil, notFoundOr(err, "用户不存在")
	}
	if len(state.RoleCodes) == 0 {
		return []*model.SysMenu{}, nil
	}
	ids, err := s.roleRepo.GetMenuIDsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []*model.SysMenu{}, nil
	}
	menus, err := s.menuRepo.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	// Filter: only directories (0) and menus (1), visible and enabled
	visible := make([]model.SysMenu, 0, len(menus))
	for _, m := range menus {
		if m.Type <= 1 && m.Visible == 1 && m.Status == 1 {
			visible = append(visible, m)
		}
	}

	return repository.BuildMenuTree(visible, 0), nil
}

// GetUserPermissions returns all permission identifiers (including buttons) for a user.
func (s *MenuService) GetUserPermissions(ctx context.Context, userID uint) ([]string, error) {
	state, err := s.userRepo.GetAuthState(ctx, userID)
	if err != nil {
		return nil, notFoundOr(err, "用户不存在")
	}
	if slices.Contains(state.RoleCodes, model.SuperAdminRoleCode) {
		return []string{"*"}, nil
	}
	if len(state.RoleCodes) == 0 {
		return []string{}, nil
	}
	ids, err := s.roleRepo.GetMenuIDsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.menuRepo.PermissionsByIDs(ctx, ids)
}
