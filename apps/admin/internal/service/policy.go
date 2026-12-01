package service

import (
	"context"
	"fmt"

	"github.com/casbin/casbin/v2"
	gormadapter "github.com/casbin/gorm-adapter/v3"

	"github.com/kar1hsu/backplane/apps/admin/internal/cache"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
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

// update keeps the role/menu changes and Casbin's auto-saved rules on the same
// database transaction. Only publish the staged enforcer after commit, so a
// failed write (including commit) leaves both storage and authorization intact.
func (s *PolicyService) update(ctx context.Context, change func(context.Context, *casbin.Enforcer) error) error {
	if err := s.commit(ctx, change); err != nil {
		return err
	}
	s.cache.ClearAllPermissionCache()
	return nil
}

func (s *PolicyService) commit(ctx context.Context, change func(context.Context, *casbin.Enforcer) error) error {
	lock := s.enforcer.GetLock()
	lock.Lock()
	defer lock.Unlock()

	var next *casbin.Enforcer
	err := s.roleRepo.Transaction(ctx, func(ctx context.Context) error {
		tx := s.roleRepo.DB(ctx)
		gormadapter.TurnOffAutoMigrate(tx)
		adapter, err := gormadapter.NewAdapterByDB(tx)
		if err != nil {
			return err
		}
		next, err = casbin.NewEnforcer(s.enforcer.GetModel().Copy(), adapter)
		if err != nil {
			return err
		}
		return change(ctx, next)
	})
	if err != nil {
		return err
	}
	next.SetAdapter(s.enforcer.GetAdapter())
	s.enforcer.Enforcer = next
	return nil
}

// Rebuilding a role from its enabled menus also replaces its direct API grants.
func (s *PolicyService) rebuildRolePolicies(ctx context.Context, enforcer *casbin.Enforcer, roles []model.SysRole) error {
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

		if err := replaceRolePolicies(enforcer, role.Code, policies); err != nil {
			return err
		}
	}
	return nil
}

func replaceRolePolicies(enforcer *casbin.Enforcer, code string, policies rolePolicies) error {
	if _, err := enforcer.RemoveFilteredPolicy(0, code); err != nil {
		return fmt.Errorf("清除旧权限策略失败: %w", err)
	}
	if len(policies.rules) > 0 {
		if _, err := enforcer.AddPolicies(policies.rules); err != nil {
			return fmt.Errorf("写入权限策略失败: %w", err)
		}
	}
	return nil
}

// rebuildPoliciesForMenus re-syncs every role holding one of menuIDs.
func (s *PolicyService) rebuildPoliciesForMenus(ctx context.Context, enforcer *casbin.Enforcer, menuIDs []uint) error {
	roles, err := s.roleRepo.ListByMenuIDs(ctx, menuIDs)
	if err != nil {
		return err
	}
	return s.rebuildRolePolicies(ctx, enforcer, roles)
}
