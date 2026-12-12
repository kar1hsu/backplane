package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/response"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"gorm.io/gorm"
)

type DictionaryHandler struct {
	svc *service.DictionaryService
}

func NewDictionaryHandler(svc *service.DictionaryService) *DictionaryHandler {
	return &DictionaryHandler{svc: svc}
}

func dictionaryError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrDictionaryInput):
		response.Fail(c, errcode.ErrParam, err.Error())
	case errors.Is(err, service.ErrDictionaryRevision), errors.Is(err, service.ErrDictionaryReferencesChanged),
		errors.Is(err, service.ErrDictionaryInUse), errors.Is(err, service.ErrDictionaryEnabled), errors.Is(err, service.ErrDictionaryCodeUsed):
		response.Fail(c, http.StatusConflict, err.Error())
	case errors.Is(err, gorm.ErrRecordNotFound):
		response.Fail(c, errcode.ErrNotFound, "字典不存在")
	default:
		_ = c.Error(err)
		response.Fail(c, errcode.ErrServer, "字典操作失败，请稍后重试")
	}
}

func dictionaryID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, strconv.IntSize)
	if err != nil || id < 1 {
		response.Fail(c, errcode.ErrParam, "字典 ID 须为正整数")
		return 0, false
	}
	return uint(id), true
}

func (h *DictionaryHandler) List(c *gin.Context) {
	var enabled *bool
	switch c.Query("enabled") {
	case "", "all":
	case "true", "enabled", "1":
		value := true
		enabled = &value
	case "false", "disabled", "0":
		value := false
		enabled = &value
	default:
		response.Fail(c, errcode.ErrParam, "启停筛选值无效")
		return
	}
	p := GetPagination(c)
	list, total, err := h.svc.List(c.Request.Context(), p.Page, p.PageSize, c.Query("keyword"), enabled)
	if err != nil {
		dictionaryError(c, err)
		return
	}
	response.OK(c, gin.H{"list": list, "total": total, "page": p.Page, "page_size": p.PageSize})
}

func (h *DictionaryHandler) GetByID(c *gin.Context) {
	id, ok := dictionaryID(c)
	if !ok {
		return
	}
	data, err := h.svc.GetByID(c.Request.Context(), operatorFrom(c), id)
	if err != nil {
		dictionaryError(c, err)
		return
	}
	response.OK(c, data)
}

func (h *DictionaryHandler) Create(c *gin.Context) {
	var req service.CreateDictionaryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "字典请求格式错误："+err.Error())
		return
	}
	data, err := h.svc.Create(c.Request.Context(), &req)
	if err != nil {
		dictionaryError(c, err)
		return
	}
	response.OK(c, data)
}

func (h *DictionaryHandler) Update(c *gin.Context) {
	id, ok := dictionaryID(c)
	if !ok {
		return
	}
	var req service.UpdateDictionaryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "字典请求格式错误："+err.Error())
		return
	}
	data, err := h.svc.Update(c.Request.Context(), id, &req)
	if err != nil {
		dictionaryError(c, err)
		return
	}
	response.OK(c, data)
}

func (h *DictionaryHandler) Delete(c *gin.Context) {
	id, ok := dictionaryID(c)
	if !ok {
		return
	}
	revision, err := strconv.ParseInt(c.Query("revision"), 10, 64)
	if err != nil || revision < 1 {
		response.Fail(c, errcode.ErrParam, "revision 须为正整数")
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id, revision); err != nil {
		dictionaryError(c, err)
		return
	}
	response.OK(c, nil)
}
