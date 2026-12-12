package handler

import (
	"strconv"

	"go.uber.org/zap"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/response"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
)

type RoleHandler struct {
	svc *service.RoleService
	log *zap.SugaredLogger
}

func NewRoleHandler(svc *service.RoleService, log *zap.SugaredLogger) *RoleHandler {
	return &RoleHandler{svc: svc, log: log}
}

func (h *RoleHandler) Create(c *gin.Context) {
	var req service.CreateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.Create(c.Request.Context(), operatorFrom(c), &req); err != nil {
		failWith(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *RoleHandler) GetByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	if c.Query("preview") == "1" {
		preview, err := h.svc.Preview(c.Request.Context(), operatorFrom(c), uint(id))
		if err != nil {
			failLookup(h.log, c, err, errcode.ErrRoleNotFound, "角色不存在")
			return
		}
		response.OK(c, preview)
		return
	}
	role, err := h.svc.GetByID(c.Request.Context(), uint(id))
	if err != nil {
		failLookup(h.log, c, err, errcode.ErrRoleNotFound, "角色不存在")
		return
	}
	response.OK(c, role)
}

func (h *RoleHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	var req service.UpdateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.Update(c.Request.Context(), operatorFrom(c), uint(id), &req); err != nil {
		failWith(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *RoleHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	if err := h.svc.Delete(c.Request.Context(), operatorFrom(c), uint(id)); err != nil {
		failWith(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *RoleHandler) List(c *gin.Context) {
	p := GetPagination(c)
	roles, total, err := h.svc.List(c.Request.Context(), p.Page, p.PageSize)
	if err != nil {
		response.Fail(c, errcode.ErrServer, err.Error())
		return
	}
	response.OK(c, gin.H{
		"list":  roles,
		"total": total,
		"page":  p.Page,
		"size":  p.PageSize,
	})
}

func (h *RoleHandler) ListAll(c *gin.Context) {
	roles, err := h.svc.ListAll(c.Request.Context())
	if err != nil {
		response.Fail(c, errcode.ErrServer, err.Error())
		return
	}
	response.OK(c, roles)
}

func (h *RoleHandler) SetMenus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	var req service.SetRoleMenusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.SetMenus(c.Request.Context(), operatorFrom(c), uint(id), req.MenuIDs); err != nil {
		failWith(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *RoleHandler) SetAPIs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	var req service.SetRoleAPIsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.SetAPIs(c.Request.Context(), operatorFrom(c), uint(id), req.APIs); err != nil {
		failWith(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *RoleHandler) GetAPIs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	apis, err := h.svc.GetAPIs(c.Request.Context(), uint(id))
	if err != nil {
		response.Fail(c, errcode.ErrServer, err.Error())
		return
	}
	response.OK(c, apis)
}
