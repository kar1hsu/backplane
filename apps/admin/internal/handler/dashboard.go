package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/response"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
)

func Dashboard(svc *service.DashboardService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		response.OK(c, svc.Overview(c.Request.Context(), operatorFrom(c)))
	}
}
