package handler

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/cache"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/middleware"
	"github.com/kar1hsu/backplane/apps/admin/internal/response"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"github.com/kar1hsu/backplane/internal/model"
)

type AuthHandler struct {
	svc   *service.AuthService
	users *service.UserService
	menus *service.MenuService
	cache *cache.Cache
	audit *middleware.AuditLog
}

func NewAuthHandler(svc *service.AuthService, users *service.UserService, menus *service.MenuService, cache *cache.Cache, audit *middleware.AuditLog) *AuthHandler {
	return &AuthHandler{svc: svc, users: users, menus: menus, cache: cache, audit: audit}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req service.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// Public endpoint: do not echo validator internals back to the client.
		h.audit.RecordLogin(c, "登录", 0, req.Username, false, "登录参数无效")
		response.Fail(c, errcode.ErrParam, "请输入有效的用户名和密码")
		return
	}

	res, err := h.svc.Login(c.Request.Context(), &req, c.ClientIP())
	if err != nil {
		// 审计失败登录：用尝试的用户名，userID 记 0
		h.audit.RecordLogin(c, "登录", 0, req.Username, false, err.Error())
		response.Fail(c, errcode.ErrPasswordWrong, err.Error())
		return
	}

	h.audit.RecordLogin(c, "登录", res.UserID, req.Username, true, "")
	response.OK(c, res)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	authHeader := c.GetHeader("Authorization")
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) == 2 {
		if err := h.svc.Logout(c.Request.Context(), parts[1]); err != nil {
			h.audit.RecordLogin(c, "登出", middleware.GetUserID(c), middleware.GetUsername(c), false, "退出登录失败")
			response.Fail(c, errcode.ErrServer, "退出登录失败")
			return
		}
	}

	userID := middleware.GetUserID(c)
	h.cache.ClearUserPermissions(userID)

	h.audit.RecordLogin(c, "登出", userID, middleware.GetUsername(c), true, "")
	response.OK(c, nil)
}

func (h *AuthHandler) GetProfile(c *gin.Context) {
	userID := middleware.GetUserID(c)
	user, err := h.users.GetProfile(c.Request.Context(), userID)
	if err != nil {
		response.Fail(c, errcode.ErrUserNotFound, err.Error())
		return
	}
	response.OK(c, struct {
		*model.SysUser
		Timezone string `json:"timezone"`
	}{SysUser: user, Timezone: time.Local.String()})
}

func (h *AuthHandler) UpdateProfile(c *gin.Context) {
	var req service.UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "请检查昵称和头像地址")
		return
	}
	if err := h.users.UpdateProfile(c.Request.Context(), operatorFrom(c), &req); err != nil {
		failWith(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var req service.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam, "请填写当前密码及 6 至 72 位的新密码")
		return
	}
	if err := h.users.ChangePassword(c.Request.Context(), operatorFrom(c), &req); err != nil {
		failWith(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *AuthHandler) GetPermissions(c *gin.Context) {
	userID := middleware.GetUserID(c)

	// Try cache first
	if perms, ok := h.cache.GetUserPermissions(userID); ok {
		response.OK(c, perms)
		return
	}

	perms, err := h.menus.GetUserPermissions(c.Request.Context(), userID)
	if err != nil {
		response.Fail(c, errcode.ErrServer, err.Error())
		return
	}

	_ = h.cache.SetUserPermissions(userID, perms)
	response.OK(c, perms)
}
