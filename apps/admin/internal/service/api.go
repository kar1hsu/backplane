package service

import (
	"context"
	"strings"

	"github.com/casbin/casbin/v2"

	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
)

type APIService struct {
	apiRepo  *repository.ApiRepo
	menuRepo *repository.MenuRepo
	policies *PolicyService
}

func NewAPIService(apiRepo *repository.ApiRepo, menuRepo *repository.MenuRepo, policies *PolicyService) *APIService {
	return &APIService{apiRepo: apiRepo, menuRepo: menuRepo, policies: policies}
}

// The RBAC matcher compares methods exactly (r.act == p.act), so methods are
// stored upper-case and limited to what the router serves.
type CreateAPIRequest struct {
	Path        string `json:"path" binding:"required,startswith=/"`
	Method      string `json:"method" binding:"required,oneof=GET POST PUT DELETE PATCH get post put delete patch"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

type UpdateAPIRequest struct {
	Path        string `json:"path" binding:"omitempty,startswith=/"`
	Method      string `json:"method" binding:"omitempty,oneof=GET POST PUT DELETE PATCH get post put delete patch"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

// API records are the path/method pairs that menus grant, so editing them
// changes what roles may call: super-admin only.
const apiWriteForbiddenMsg = "只有超级管理员可以修改 API 定义"

func (s *APIService) Create(ctx context.Context, op Operator, req *CreateAPIRequest) error {
	if err := requireSuperAdmin(op, apiWriteForbiddenMsg); err != nil {
		return err
	}
	api := &model.SysAPI{
		Path:        req.Path,
		Method:      strings.ToUpper(req.Method),
		Group:       req.Group,
		Description: req.Description,
	}
	return s.apiRepo.Create(ctx, api)
}

func (s *APIService) GetByID(ctx context.Context, id uint) (*model.SysAPI, error) {
	return s.apiRepo.GetByID(ctx, id)
}

func (s *APIService) Update(ctx context.Context, op Operator, id uint, req *UpdateAPIRequest) error {
	if err := requireSuperAdmin(op, apiWriteForbiddenMsg); err != nil {
		return err
	}
	return s.policies.update(ctx, func(ctx context.Context, enforcer *casbin.Enforcer) error {
		api, err := s.apiRepo.GetByID(ctx, id)
		if err != nil {
			return notFoundOr(err, "API 不存在")
		}
		oldPath, oldMethod := api.Path, api.Method
		if req.Path != "" {
			api.Path = req.Path
		}
		if req.Method != "" {
			api.Method = strings.ToUpper(req.Method)
		}
		if req.Group != "" {
			api.Group = req.Group
		}
		if req.Description != "" {
			api.Description = req.Description
		}
		if err := s.apiRepo.Update(ctx, api); err != nil {
			return err
		}
		if api.Path == oldPath && api.Method == oldMethod {
			return nil
		}
		// Roles were granted the old path/method; re-grant what their menus bind.
		menuIDs, err := s.menuRepo.IDsByAPI(ctx, id)
		if err != nil {
			return err
		}
		return s.policies.rebuildPoliciesForMenus(ctx, enforcer, menuIDs)
	})
}

func (s *APIService) Delete(ctx context.Context, op Operator, id uint) error {
	if err := requireSuperAdmin(op, apiWriteForbiddenMsg); err != nil {
		return err
	}
	return s.policies.update(ctx, func(ctx context.Context, enforcer *casbin.Enforcer) error {
		// Collect the affected menus before the delete unbinds them.
		menuIDs, err := s.menuRepo.IDsByAPI(ctx, id)
		if err != nil {
			return err
		}
		if err := s.apiRepo.Delete(ctx, id); err != nil {
			return err
		}
		return s.policies.rebuildPoliciesForMenus(ctx, enforcer, menuIDs)
	})
}

func (s *APIService) List(ctx context.Context, page, pageSize int) ([]model.SysAPI, int64, error) {
	return s.apiRepo.PageList(ctx, page, pageSize, &sharedrepo.QueryOptions{
		OrderColumns: repository.GroupOrder,
	})
}

func (s *APIService) ListAll(ctx context.Context) ([]model.SysAPI, error) {
	return s.apiRepo.ListAll(ctx)
}
