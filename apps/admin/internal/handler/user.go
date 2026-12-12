package handler

import (
	"strconv"

	"go.uber.org/zap"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/middleware"
	"github.com/kar1hsu/backplane/apps/admin/internal/response"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
)

type UserHandler struct {
	svc *service.UserService
	log *zap.SugaredLogger
}

func NewUserHandler(svc *service.UserService, log *zap.SugaredLogger) *UserHandler {
	return &UserHandler{svc: svc, log: log}
}

func (h *UserHandler) Create(c *gin.Context) {
	var req service.CreateUserRequest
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

func (h *UserHandler) GetByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}

	user, err := h.svc.GetByID(c.Request.Context(), uint(id))
	if err != nil {
		failLookup(h.log, c, err, errcode.ErrUserNotFound, "用户不存在")
		return
	}
	response.OK(c, user)
}

func (h *UserHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}

	var req service.UpdateUserRequest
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

func (h *UserHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}

	if err := h.svc.Delete(c.Request.Context(), uint(id), middleware.GetUserID(c)); err != nil {
		failWith(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *UserHandler) List(c *gin.Context) {
	var filter service.UserFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		response.Fail(c, errcode.ErrParam, "用户筛选条件无效")
		return
	}
	p := GetPagination(c)
	users, total, err := h.svc.List(c.Request.Context(), p.Page, p.PageSize, filter)
	if err != nil {
		response.Fail(c, errcode.ErrServer, err.Error())
		return
	}
	response.OK(c, gin.H{
		"list":  users,
		"total": total,
		"page":  p.Page,
		"size":  p.PageSize,
	})
}
