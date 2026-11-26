package handler

import (
	"strconv"

	"go.uber.org/zap"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/services/admin/internal/errcode"
	"github.com/kar1hsu/backplane/services/admin/internal/response"
	"github.com/kar1hsu/backplane/services/admin/internal/service"
)

type APIHandler struct {
	svc *service.APIService
	log *zap.SugaredLogger
}

func NewAPIHandler(svc *service.APIService, log *zap.SugaredLogger) *APIHandler {
	return &APIHandler{svc: svc, log: log}
}

func (h *APIHandler) Create(c *gin.Context) {
	var req service.CreateAPIRequest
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

func (h *APIHandler) GetByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	api, err := h.svc.GetByID(c.Request.Context(), uint(id))
	if err != nil {
		failLookup(h.log, c, err, errcode.ErrNotFound, "API 不存在")
		return
	}
	response.OK(c, api)
}

func (h *APIHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	var req service.UpdateAPIRequest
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

func (h *APIHandler) Delete(c *gin.Context) {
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

func (h *APIHandler) List(c *gin.Context) {
	p := GetPagination(c)
	apis, total, err := h.svc.List(c.Request.Context(), p.Page, p.PageSize)
	if err != nil {
		response.Fail(c, errcode.ErrServer, err.Error())
		return
	}
	response.OK(c, gin.H{
		"list":  apis,
		"total": total,
		"page":  p.Page,
		"size":  p.PageSize,
	})
}

func (h *APIHandler) ListAll(c *gin.Context) {
	apis, err := h.svc.ListAll(c.Request.Context())
	if err != nil {
		response.Fail(c, errcode.ErrServer, err.Error())
		return
	}
	response.OK(c, apis)
}
