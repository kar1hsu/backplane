package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/casbin/casbin/v2"

	"github.com/kar1hsu/backplane/apps/admin/internal/audit"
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
	Path        string `json:"path" binding:"required,max=255,startswith=/"`
	Method      string `json:"method" binding:"required,max=16,oneof=GET POST PUT DELETE PATCH get post put delete patch"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

type UpdateAPIRequest struct {
	Path        string `json:"path" binding:"omitempty,max=255,startswith=/"`
	Method      string `json:"method" binding:"omitempty,max=16,oneof=GET POST PUT DELETE PATCH get post put delete patch"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

// API records are the path/method pairs that menus grant, so editing them
// changes what roles may call: super-admin only.
const apiWriteForbiddenMsg = "只有超级管理员可以修改 API 定义"

func validateAPIPath(path string) error {
	if !strings.HasPrefix(path, "/") || utf8.RuneCountInString(path) > 255 {
		return errors.New("API 路径须以 / 开头，最多 255 个字符")
	}
	return nil
}

func normalizeAPIMethod(method string) (string, error) {
	switch method {
	case "GET", "POST", "PUT", "DELETE", "PATCH", "get", "post", "put", "delete", "patch":
		return strings.ToUpper(method), nil
	default:
		return "", errors.New("API 请求方法须为 GET、POST、PUT、DELETE 或 PATCH")
	}
}

func (s *APIService) Create(ctx context.Context, op Operator, req *CreateAPIRequest) error {
	if err := requireSuperAdmin(op, apiWriteForbiddenMsg); err != nil {
		return err
	}
	if err := validateAPIPath(req.Path); err != nil {
		return err
	}
	method, err := normalizeAPIMethod(req.Method)
	if err != nil {
		return err
	}
	api := &model.SysAPI{
		Path:        req.Path,
		Method:      method,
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
	values := make(map[string]any)
	if req.Path != "" {
		if err := validateAPIPath(req.Path); err != nil {
			return err
		}
		values["path"] = req.Path
	}
	var method string
	if req.Method != "" {
		var err error
		method, err = normalizeAPIMethod(req.Method)
		if err != nil {
			return err
		}
		values["method"] = method
	}
	if req.Group != "" {
		values["group"] = req.Group
	}
	if req.Description != "" {
		values["description"] = req.Description
	}
	return s.policies.mutate(ctx, func(ctx context.Context) (policyChange, error) {
		api, err := s.apiRepo.GetByID(ctx, id)
		if err != nil {
			return policyChange{}, notFoundOr(err, "API 不存在")
		}
		if req.Path != "" {
			audit.Add(ctx, "路径", api.Path, req.Path)
		}
		if method != "" {
			audit.Add(ctx, "请求方法", api.Method, method)
		}
		if req.Group != "" {
			audit.Add(ctx, "模块", api.Group, req.Group)
		}
		if req.Description != "" {
			audit.Add(ctx, "操作", api.Description, req.Description)
		}
		if err := s.apiRepo.UpdateColumns(ctx, id, values); err != nil {
			return policyChange{}, err
		}
		if (req.Path == "" || req.Path == api.Path) && (method == "" || method == api.Method) {
			return policyChange{}, nil
		}
		// Roles were granted the old path/method; re-grant what their menus bind.
		menuIDs, err := s.menuRepo.IDsByAPI(ctx, id)
		if err != nil {
			return policyChange{}, err
		}
		return policyChange{
			updateRules: func(enforcer *casbin.Enforcer) error {
				return s.policies.rebuildPoliciesForMenus(ctx, enforcer, menuIDs)
			},
			clearPermissions: true,
		}, nil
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
