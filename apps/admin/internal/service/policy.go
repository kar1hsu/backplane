package service

import (
	"context"
	"fmt"
	"sync"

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
	writeMu  sync.Mutex
}

func NewPolicyService(roleRepo *repository.RoleRepo, menuRepo *repository.MenuRepo, enforcer *casbin.SyncedEnforcer, cache *cache.Cache) *PolicyService {
	return &PolicyService{roleRepo: roleRepo, menuRepo: menuRepo, enforcer: enforcer, cache: cache}
}

type policyChange struct {
	updateRules      func(*casbin.Enforcer) error
	clearPermissions bool
}

func (s *PolicyService) update(ctx context.Context, change func(context.Context, *casbin.Enforcer) error) error {
	return s.mutate(ctx, func(ctx context.Context) (policyChange, error) {
		return policyChange{
			updateRules:      func(enforcer *casbin.Enforcer) error { return change(ctx, enforcer) },
			clearPermissions: true,
		}, nil
	})
}

func (s *PolicyService) mutate(ctx context.Context, change func(context.Context) (policyChange, error)) error {
	clearPermissions, err := s.commit(ctx, change)
	if err != nil {
		return err
	}
	if clearPermissions {
		s.cache.ClearAllPermissionCache()
	}
	return nil
}

// Serialize Admin writes that can affect authorization. The decision to stage
// Casbin rules uses the current data from the same transaction as the write.
// Only rule changes take the enforcer lock, which stays held through commit.
func (s *PolicyService) commit(ctx context.Context, change func(context.Context) (policyChange, error)) (bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	var next *casbin.Enforcer
	var clearPermissions bool
	lock := s.enforcer.GetLock()
	locked := false
	defer func() {
		if locked {
			lock.Unlock()
		}
	}()
	err := s.roleRepo.Transaction(ctx, func(ctx context.Context) error {
		plan, err := change(ctx)
		if err != nil {
			return err
		}
		clearPermissions = plan.clearPermissions
		if plan.updateRules == nil {
			return nil
		}
		lock.Lock()
		locked = true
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
		return plan.updateRules(next)
	})
	if err != nil {
		return false, err
	}
	if next != nil {
		next.SetAdapter(s.enforcer.GetAdapter())
		s.enforcer.Enforcer = next
	}
	return clearPermissions, nil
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
