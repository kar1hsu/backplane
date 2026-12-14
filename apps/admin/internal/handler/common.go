package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/middleware"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/apps/admin/internal/response"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// operatorFrom identifies the authenticated admin; AdminAuth has already
// loaded their enabled role codes from the DB.
func operatorFrom(c *gin.Context) service.Operator {
	return service.Operator{
		UserID:    middleware.GetUserID(c),
		RoleCodes: middleware.GetRoleCodes(c),
	}
}

func failWith(c *gin.Context, err error) {
	if errors.Is(err, repository.ErrUserChanged) || errors.Is(err, service.ErrRoleMenusChanged) ||
		errors.Is(err, repository.ErrMenuChanged) || errors.Is(err, repository.ErrRoleChanged) {
		response.Fail(c, http.StatusConflict, err.Error())
		return
	}
	if service.IsForbidden(err) {
		response.Fail(c, errcode.ErrForbidden, err.Error())
		return
	}
	response.Fail(c, errcode.ErrServer, err.Error())
}

// failLookup answers a GetByID error: a missing record keeps the resource's
// not-found code, while a real DB failure is logged and reported as a server
// error instead of being disguised as "not found".
func failLookup(log *zap.SugaredLogger, c *gin.Context, err error, notFoundCode int, notFoundMsg string) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Fail(c, notFoundCode, notFoundMsg)
		return
	}
	log.Errorw("lookup failed", "route", c.FullPath(), "err", err)
	response.Fail(c, errcode.ErrServer, "服务器内部错误")
}
