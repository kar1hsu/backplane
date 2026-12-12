package handler

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/response"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"go.uber.org/zap"
)

type TaskHandler struct {
	svc *service.TaskService
	log *zap.SugaredLogger
}

func NewTaskHandler(svc *service.TaskService, log *zap.SugaredLogger) *TaskHandler {
	return &TaskHandler{svc: svc, log: log}
}

func (h *TaskHandler) Overview(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	data, err := h.svc.Overview(c.Request.Context())
	if err != nil {
		h.log.Errorw("inspect task queues failed", "err", err)
		response.Unavailable(c, "任务队列暂时不可用，请稍后重试")
		return
	}
	response.OK(c, data)
}

func (h *TaskHandler) Failures(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	queue := c.Query("queue")
	state := c.DefaultQuery("state", "retry")
	if strings.TrimSpace(queue) == "" || len(queue) > 128 || (state != "retry" && state != "archived") {
		response.Fail(c, errcode.ErrParam, "请选择有效的队列和失败状态")
		return
	}
	p := GetPagination(c)
	rows, total, err := h.svc.Failures(queue, state, p.Page, p.PageSize)
	if err != nil {
		h.log.Errorw("inspect failed tasks failed", "err", err)
		response.Unavailable(c, "任务队列暂时不可用，请稍后重试")
		return
	}
	response.OK(c, gin.H{"list": rows, "total": total, "page": p.Page, "page_size": p.PageSize})
}
