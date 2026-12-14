package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/apps/admin/internal/response"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"github.com/kar1hsu/backplane/internal/setting"
)

type ConfigHandler struct {
	svc *service.ConfigService
}

func NewConfigHandler(svc *service.ConfigService) *ConfigHandler {
	return &ConfigHandler{svc: svc}
}

func configFailure(c *gin.Context, err error) {
	// The database commit already succeeded. Retrying the write would conflict
	// with the new revision, so clients should only retry the cache refresh.
	if errors.Is(err, service.ErrConfigSyncPending) {
		_ = c.Error(err)
		response.OK(c, gin.H{"cache_status": "pending"})
		return
	}
	if errors.Is(err, repository.ErrConfigChanged) {
		response.Fail(c, http.StatusConflict, err.Error())
		return
	}
	if errors.Is(err, setting.ErrOperationLogRetainDays) || errors.Is(err, service.ErrConfigBatchTooLarge) {
		response.Fail(c, errcode.ErrParam, err.Error())
		return
	}
	response.Fail(c, errcode.ErrServer, err.Error())
}

func (h *ConfigHandler) List(c *gin.Context) {
	if c.Query("view") == "overview" {
		overview, err := h.svc.Overview(c.Request.Context(), c.Query("group"))
		if err != nil {
			configFailure(c, err)
			return
		}
		response.OK(c, overview)
		return
	}
	list, err := h.svc.List(c.Request.Context(), c.Query("group"))
	if err != nil {
		response.Fail(c, errcode.ErrServer, err.Error())
		return
	}
	response.OK(c, list)
}

func (h *ConfigHandler) Dictionaries(c *gin.Context) {
	rows, err := h.svc.Dictionaries(c.Request.Context())
	if err != nil {
		configFailure(c, err)
		return
	}
	response.OK(c, rows)
}

func (h *ConfigHandler) Create(c *gin.Context) {
	var req service.CreateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.Create(c.Request.Context(), &req); err != nil {
		configFailure(c, err)
		return
	}
	response.OK(c, nil)
}

type batchUpdateConfigReq struct {
	Items []service.ConfigItem `json:"items" binding:"required,dive"`
}

func (h *ConfigHandler) BatchUpdate(c *gin.Context) {
	var req batchUpdateConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.BatchUpdate(c.Request.Context(), req.Items); err != nil {
		configFailure(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *ConfigHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	var req service.UpdateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.Update(c.Request.Context(), uint(id), &req); err != nil {
		configFailure(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *ConfigHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	revision, err := strconv.ParseInt(c.Query("revision"), 10, 64)
	if err != nil || revision < 1 {
		response.Fail(c, errcode.ErrParam, "配置版本须为正整数")
		return
	}
	if err := h.svc.Delete(c.Request.Context(), uint(id), revision); err != nil {
		configFailure(c, err)
		return
	}
	response.OK(c, nil)
}

// Refresh re-syncs the cache. ?key=xxx refreshes one key; no key refreshes all.
func (h *ConfigHandler) Refresh(c *gin.Context) {
	if err := h.svc.Refresh(c.Request.Context(), c.Query("key")); err != nil {
		_ = c.Error(err)
		response.Fail(c, errcode.ErrServer, "缓存同步失败，请稍后重试")
		return
	}
	response.OK(c, nil)
}
