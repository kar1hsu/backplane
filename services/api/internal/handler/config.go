package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/services/api/internal/repository"
	"github.com/kar1hsu/backplane/services/api/internal/response"
	"go.uber.org/zap"
)

type ConfigHandler struct {
	repo *repository.ConfigRepo
	log  *zap.SugaredLogger
}

func NewConfigHandler(repo *repository.ConfigRepo, log *zap.SugaredLogger) *ConfigHandler {
	return &ConfigHandler{repo: repo, log: log}
}

// Public returns is_public configs as a key→value map for the unauthenticated
// SPA bootstrap (e.g. site name / logo on the login page).
func (h *ConfigHandler) Public(c *gin.Context) {
	configs, err := h.repo.ListPublic(c.Request.Context())
	if err != nil {
		// Unauthenticated endpoint: log the cause, don't echo DB errors.
		h.log.Errorw("list public configs failed", "err", err)
		response.Fail(c, response.ErrServer, "服务器内部错误")
		return
	}
	response.OK(c, configs)
}
