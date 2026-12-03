package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/api/internal/response"
	sharedresponse "github.com/kar1hsu/backplane/internal/response"
	"github.com/kar1hsu/backplane/internal/server"
)

type HealthHandler struct {
	readiness *server.Readiness
}

func NewHealthHandler(readiness *server.Readiness) *HealthHandler {
	return &HealthHandler{readiness: readiness}
}

func (h *HealthHandler) Ready(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	checks := h.readiness.Check(c.Request.Context())
	if !checks.Ready() {
		sharedresponse.JSON(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, "service unavailable",
			gin.H{"status": "unavailable", "checks": checks})
		return
	}
	response.OK(c, gin.H{"status": "ok", "checks": checks})
}

func (h *HealthHandler) Health(c *gin.Context) {
	response.OK(c, gin.H{
		"status": "ok",
	})
}
