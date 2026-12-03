package service

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/casbin/casbin/v2"

	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"gorm.io/gorm"
)

type RoleService struct {
	roleRepo *repository.RoleRepo
	menuRepo *repository.MenuRepo
	policies *PolicyService
}

func NewRoleService(roleRepo *repository.RoleRepo, menuRepo *repository.MenuRepo, policies *PolicyService) *RoleService {
	return &RoleService{roleRepo: roleRepo, menuRepo: menuRepo, policies: policies}
}

type CreateRoleRequest struct {
	Name   string `json:"name" binding:"required"`
	Code   string `json:"code" binding:"required,max=64"`
	Sort   int    `json:"sort"`
	Status *int8  `json:"status" binding:"omitempty,oneof=0 1"`
	Remark string `json:"remark"`
}

// UpdateRoleRequest: nil fields are left unchanged; a non-nil empty remark
// clears it.
type UpdateRoleRequest struct {
	Name   *string `json:"name" binding:"omitempty,min=1"`
	Sort   *int    `json:"sort"`
	Status *int8   `json:"status" binding:"omitempty,oneof=0 1"`
	Remark *string `json:"remark"`
}

type SetRoleMenusRequest struct {
	MenuIDs []uint `json:"menu_ids" binding:"required"`
}

type SetRoleAPIsRequest struct {
	APIs []RoleAPIItem `json:"apis" binding:"required,dive"`
}

type RoleAPIItem struct {
	Path   string `json:"path" binding:"required,max=255"`
	Method string `json:"method" binding:"required,max=16,oneof=GET POST PUT DELETE PATCH get post put delete patch"`
}

func (s *RoleService) Create(ctx context.Context, req *CreateRoleRequest) error {
	if req.Code == "" || utf8.RuneCountInString(req.Code) > 64 {
		return errors.New("角色编码须为 1–64 个字符")
	}
	if req.Code == model.SuperAdminRoleCode {
		return errors.New("该角色编码为系统保留，不可使用")
	}
	_, err := s.roleRepo.GetByCode(ctx, req.Code)
	if err == nil {
		return errors.New("角色编码已存在")
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	status := int8(1)
	if req.Status != nil {
		status = *req.Status
	}

	role := &model.SysRole{
		Name:   req.Name,
		Code:   req.Code,
		Sort:   req.Sort,
		Status: status,
		Remark: req.Remark,
	}
	return s.roleRepo.Transaction(ctx, func(ctx context.Context) error {
		if err := s.roleRepo.Create(ctx, role); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return errors.New("角色编码已存在")
			}
			return err
		}
		if status == 0 {
			// Create skips zero values on columns with a default (status has
			// default:1), so a disabled role would be stored as enabled.
			return s.roleRepo.UpdateColumns(ctx, role.ID, map[string]any{"status": status})
		}
		return nil
	})
}

func (s *RoleService) GetByID(ctx context.Context, id uint) (*model.SysRole, error) {
	return s.roleRepo.GetByID(ctx, id)
}

func (s *RoleService) Update(ctx context.Context, op Operator, id uint, req *UpdateRoleRequest) error {
	return s.policies.mutate(ctx, func(ctx context.Context) (policyChange, error) {
		role, err := s.roleRepo.BaseRepo.GetByID(ctx, id)
		if err != nil {
			return policyChange{}, notFoundOr(err, "角色不存在")
		}
		if err := checkRoleWritable(op, role); err != nil {
			return policyChange{}, err
		}
		// AdminAuth considers enabled roles only.
		if role.Code == model.SuperAdminRoleCode && req.Status != nil && *req.Status != 1 {
			return policyChange{}, forbidden("超级管理员角色不可禁用")
		}

		values := make(map[string]any)
		if req.Name != nil {
			values["name"] = *req.Name
		}
		if req.Sort != nil {
			values["sort"] = *req.Sort
		}
		statusChanged := req.Status != nil && *req.Status != role.Status
		if statusChanged {
			values["status"] = *req.Status
		}
		if req.Remark != nil {
			values["remark"] = *req.Remark
		}
		return policyChange{clearPermissions: statusChanged}, s.roleRepo.UpdateColumns(ctx, id, values)
	})
}

func (s *RoleService) Delete(ctx context.Context, op Operator, id uint) error {
	return s.policies.update(ctx, func(ctx context.Context, enforcer *casbin.Enforcer) error {
		role, err := s.roleRepo.GetByID(ctx, id)
		if err != nil {
			return notFoundOr(err, "角色不存在")
		}
		if role.Code == model.SuperAdminRoleCode {
			return forbidden("系统内置超级管理员角色不可删除")
		}
		if err := checkRoleWritable(op, role); err != nil {
			return err
		}

		if err := s.roleRepo.Delete(ctx, id); err != nil {
			return err
		}
		return replaceRolePolicies(enforcer, role.Code, rolePolicies{})
	})
}

func (s *RoleService) List(ctx context.Context, page, pageSize int) ([]model.SysRole, int64, error) {
	return s.roleRepo.PageList(ctx, page, pageSize, &sharedrepo.QueryOptions{
		Order: []string{"sort ASC", "id ASC"},
	})
}

func (s *RoleService) ListAll(ctx context.Context) ([]model.SysRole, error) {
	return s.roleRepo.ListAll(ctx)
}

// SetMenus assigns menus to a role and rebuilds the role's Casbin policies from
// the APIs of its enabled menus (see rebuildRolePolicies). Unknown menu IDs
// are rejected rather than inserted as blank menus by Association.Replace.
//
// A non-super admin may only grant menus they hold themselves, so the "edit
// role" permission cannot be used to hand out more than the operator has.
func (s *RoleService) SetMenus(ctx context.Context, op Operator, roleID uint, menuIDs []uint) error {
	return s.policies.update(ctx, func(ctx context.Context, enforcer *casbin.Enforcer) error {
		role, err := s.roleRepo.GetByID(ctx, roleID)
		if err != nil {
			return notFoundOr(err, "角色不存在")
		}
		if err := checkRoleWritable(op, role); err != nil {
			return err
		}
		if !op.IsSuperAdmin() {
			owned, err := s.roleRepo.GetMenuIDsByCodes(ctx, op.RoleCodes)
			if err != nil {
				return err
			}
			ownedSet := make(map[uint]struct{}, len(owned))
			for _, id := range owned {
				ownedSet[id] = struct{}{}
			}
			for _, id := range menuIDs {
				if _, ok := ownedSet[id]; !ok {
					return forbidden("只能分配自己拥有的菜单权限")
				}
			}
		}

		menuIDs = uniqueIDs(menuIDs)
		if n, err := s.menuRepo.CountIDs(ctx, menuIDs); err != nil {
			return err
		} else if n != int64(len(menuIDs)) {
			return errors.New("菜单不存在")
		}

		if err := s.roleRepo.SetMenus(ctx, roleID, menuIDs); err != nil {
			return err
		}
		return s.policies.rebuildRolePolicies(ctx, enforcer, []model.SysRole{*role})
	})
}

// SetAPIs grants raw API rules, bypassing menus, so it is super-admin only.
func (s *RoleService) SetAPIs(ctx context.Context, op Operator, roleID uint, apis []RoleAPIItem) error {
	if err := requireSuperAdmin(op, "只有超级管理员可以直接配置角色的 API 权限"); err != nil {
		return err
	}
	normalized := make([]RoleAPIItem, 0, len(apis))
	for _, api := range apis {
		if api.Path == "" || utf8.RuneCountInString(api.Path) > 255 {
			return errors.New("API 路径须为 1–255 个字符")
		}
		method, err := normalizeAPIMethod(api.Method)
		if err != nil {
			return err
		}
		normalized = append(normalized, RoleAPIItem{Path: api.Path, Method: method})
	}
	return s.policies.update(ctx, func(ctx context.Context, enforcer *casbin.Enforcer) error {
		role, err := s.roleRepo.GetByID(ctx, roleID)
		if err != nil {
			return notFoundOr(err, "角色不存在")
		}

		var policies rolePolicies
		for _, api := range normalized {
			policies.add(role.Code, api.Path, api.Method)
		}
		return replaceRolePolicies(enforcer, role.Code, policies)
	})
}

// rolePolicies collects (role, path, method) rules without duplicates. Menus
// often share an API (用户详情 and 编辑用户 both grant GET /admin/users/:id),
// and casbin_rule has a unique index on the rule fields.
type rolePolicies struct {
	rules [][]string
	seen  map[[3]string]struct{}
}

func (p *rolePolicies) add(roleCode, path, method string) {
	key := [3]string{roleCode, path, method}
	if _, ok := p.seen[key]; ok {
		return
	}
	if p.seen == nil {
		p.seen = make(map[[3]string]struct{})
	}
	p.seen[key] = struct{}{}
	p.rules = append(p.rules, []string{roleCode, path, method})
}

// checkRoleWritable: only a super admin may change the super-admin role, and a
// non-super admin may not change a role they hold, which would let them grant
// themselves more permissions.
func checkRoleWritable(op Operator, role *model.SysRole) error {
	if op.IsSuperAdmin() {
		return nil
	}
	if role.Code == model.SuperAdminRoleCode {
		return forbidden("只有超级管理员可以修改超级管理员角色")
	}
	if op.holdsRole(role.Code) {
		return forbidden("不能修改自己所属的角色")
	}
	return nil
}

func (s *RoleService) GetAPIs(ctx context.Context, roleID uint) ([]RoleAPIItem, error) {
	role, err := s.roleRepo.GetByID(ctx, roleID)
	if err != nil {
		return nil, notFoundOr(err, "角色不存在")
	}

	policies := s.policies.enforcer.GetFilteredPolicy(0, role.Code)
	items := make([]RoleAPIItem, 0, len(policies))
	for _, p := range policies {
		if len(p) >= 3 {
			items = append(items, RoleAPIItem{Path: p[1], Method: p[2]})
		}
	}
	return items, nil
}
