package middleware

import (
	"github.com/casbin/casbin/v2"
	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/services/admin/internal/response"
	"go.uber.org/zap"
)

func CasbinRBAC(enforcer *casbin.SyncedEnforcer, log *zap.SugaredLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		roleCodes := GetRoleCodes(c)
		if len(roleCodes) == 0 {
			response.Forbidden(c, "无法获取用户角色")
			return
		}

		obj := c.Request.URL.Path
		act := c.Request.Method

		// 多角色：任一角色是超管或拥有该权限即放行
		for _, rc := range roleCodes {
			if rc == model.SuperAdminRoleCode {
				c.Next()
				return
			}
			ok, err := enforcer.Enforce(rc, obj, act)
			if err != nil {
				log.Errorw("casbin enforce error", "error", err)
				response.Forbidden(c, "权限校验异常")
				return
			}
			if ok {
				c.Next()
				return
			}
		}

		response.Forbidden(c, "无访问权限")
	}
}
