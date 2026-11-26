package service

import (
	"context"
	"fmt"

	"github.com/casbin/casbin/v2"

	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/services/admin/internal/cache"
	"github.com/kar1hsu/backplane/services/admin/internal/repository"
)

type PolicyService struct {
	roleRepo *repository.RoleRepo
	menuRepo *repository.MenuRepo
	enforcer *casbin.SyncedEnforcer
	cache    *cache.Cache
}

func NewPolicyService(roleRepo *repository.RoleRepo, menuRepo *repository.MenuRepo, enforcer *casbin.SyncedEnforcer, cache *cache.Cache) *PolicyService {
	return &PolicyService{roleRepo: roleRepo, menuRepo: menuRepo, enforcer: enforcer, cache: cache}
}

// rebuildRolePolicies recomputes each role's Casbin rules from the APIs of its
// enabled menus. Menus are the source of truth, so rules granted directly with
// SetAPIs are replaced as well. Call it after any change that affects what a
// role's menus grant: menu assignment, a menu's APIs or status, or an API's
// path or method.
//
// The enforcer auto-saves each change to the DB. It cannot join the caller's
// DB transaction, so call this after committing; on error the in-memory policy
// is reloaded from the DB to stay consistent.
func (s *PolicyService) rebuildRolePolicies(ctx context.Context, roles []model.SysRole) error {
	for _, role := range roles {
		menus, err := s.roleRepo.GetMenusByRoleID(ctx, role.ID)
		if err != nil {
			return err
		}
		enabledIDs := make([]uint, 0, len(menus))
		for _, m := range menus {
			if m.Status == 1 {
				enabledIDs = append(enabledIDs, m.ID)
			}
		}
		var policies rolePolicies
		if len(enabledIDs) > 0 {
			withAPIs, err := s.menuRepo.GetByIDs(ctx, enabledIDs)
			if err != nil {
				return err
			}
			for _, m := range withAPIs {
				for _, api := range m.APIs {
					policies.add(role.Code, api.Path, api.Method)
				}
			}
		}

		if _, err := s.enforcer.RemoveFilteredPolicy(0, role.Code); err != nil {
			return s.reloadPolicyError("清除旧权限策略失败", err)
		}
		if len(policies.rules) > 0 {
			if _, err := s.enforcer.AddPolicies(policies.rules); err != nil {
				return s.reloadPolicyError("写入权限策略失败", err)
			}
		}
	}
	s.cache.ClearAllPermissionCache()
	return nil
}

// rebuildPoliciesForMenus re-syncs every role holding one of menuIDs.
func (s *PolicyService) rebuildPoliciesForMenus(ctx context.Context, menuIDs []uint) error {
	roles, err := s.roleRepo.ListByMenuIDs(ctx, menuIDs)
	if err != nil {
		return err
	}
	return s.rebuildRolePolicies(ctx, roles)
}

func (s *PolicyService) reloadPolicyError(operation string, cause error) error {
	if err := s.enforcer.LoadPolicy(); err != nil {
		return fmt.Errorf("%s: %w; 回滚内存策略失败: %v", operation, cause, err)
	}
	return fmt.Errorf("%s: %w", operation, cause)
}
