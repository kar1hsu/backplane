package router

import (
	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/handler"
	"github.com/kar1hsu/backplane/apps/admin/internal/middleware"
	"github.com/kar1hsu/backplane/internal/model"
)

// maxRequestBodyBytes bounds admin request bodies; every admin endpoint takes
// a small JSON payload, including the unauthenticated login.
const maxRequestBodyBytes int64 = 2 << 20

type Routes struct {
	Health        *handler.HealthHandler
	Auth          *handler.AuthHandler
	Users         *handler.UserHandler
	Roles         *handler.RoleHandler
	Menus         *handler.MenuHandler
	APIs          *handler.APIHandler
	OperationLogs *handler.OperationLogHandler
	Configs       *handler.ConfigHandler
	Dictionaries  *handler.DictionaryHandler
	Tasks         *handler.TaskHandler
	Dashboard     gin.HandlerFunc
	Authenticate  gin.HandlerFunc
	Audit         gin.HandlerFunc
	Authorize     gin.HandlerFunc
}

func (Routes) Name() string {
	return "admin"
}

func (routes Routes) RegisterRoutes(rg *gin.RouterGroup) {
	// Registered first so it applies to every route below.
	rg.Use(middleware.BodyLimit(maxRequestBodyBytes))

	// Public routes (no auth required)
	rg.GET("/ready", routes.Health.Ready)
	rg.POST("/login", routes.Auth.Login)

	// Signed-in routes. The dashboard filters each section by its source permission.
	authenticated := rg.Group("", routes.Authenticate)
	{
		authenticated.POST("/logout", routes.Auth.Logout)
		authenticated.GET("/dashboard", routes.Dashboard)
		authenticated.GET("/profile", routes.Auth.GetProfile)
		authenticated.PUT("/profile", routes.Audit, routes.Auth.UpdateProfile)
		authenticated.PUT("/profile/password", routes.Audit, routes.Auth.ChangePassword)
		authenticated.GET("/permissions", routes.Auth.GetPermissions)
		authenticated.GET("/menus/user", routes.Menus.GetUserMenuTree)
		authenticated.GET("/roles/all", routes.Roles.ListAll)
		authenticated.GET("/menus/tree", routes.Menus.GetTree)
		authenticated.GET("/apis/all", routes.APIs.ListAll)
	}

	// Protected routes (JWT + Casbin RBAC)
	// For: CRUD management operations
	// OperationLog sits between auth and RBAC so denied (403) attempts are still audited.
	auth := rg.Group("", routes.Authenticate, routes.Audit, routes.Authorize)
	{
		// Users
		auth.GET("/users", routes.Users.List)
		auth.POST("/users", routes.Users.Create)
		auth.GET("/users/:id", routes.Users.GetByID)
		auth.PUT("/users/:id", routes.Users.Update)
		auth.DELETE("/users/:id", routes.Users.Delete)

		// Roles
		auth.GET("/roles", routes.Roles.List)
		auth.POST("/roles", routes.Roles.Create)
		auth.GET("/roles/:id", routes.Roles.GetByID)
		auth.PUT("/roles/:id", routes.Roles.Update)
		auth.DELETE("/roles/:id", routes.Roles.Delete)
		auth.PUT("/roles/:id/menus", routes.Roles.SetMenus)
		auth.PUT("/roles/:id/apis", routes.Roles.SetAPIs)
		auth.GET("/roles/:id/apis", routes.Roles.GetAPIs)

		// Menus
		auth.POST("/menus", routes.Menus.Create)
		auth.GET("/menus/:id", routes.Menus.GetByID)
		auth.PUT("/menus/:id", routes.Menus.Update)
		auth.DELETE("/menus/:id", routes.Menus.Delete)

		// APIs
		auth.GET("/apis", routes.APIs.List)
		auth.POST("/apis", routes.APIs.Create)
		auth.GET("/apis/:id", routes.APIs.GetByID)
		auth.PUT("/apis/:id", routes.APIs.Update)
		auth.DELETE("/apis/:id", routes.APIs.Delete)

		// Operation logs (audit)
		auth.GET("/operation-logs", routes.OperationLogs.List(model.LogOperation))
		auth.GET("/operation-logs/:id", routes.OperationLogs.GetByID(model.LogOperation))
		auth.GET("/operation-logs/retention/preview", routes.OperationLogs.RetentionPreview)
		auth.GET("/operation-logs/export/csv", routes.OperationLogs.Export(model.LogOperation))
		auth.DELETE("/operation-logs/:id", routes.OperationLogs.Delete)
		auth.DELETE("/operation-logs", routes.OperationLogs.Clear)
		auth.GET("/login-logs", routes.OperationLogs.List(model.LogLogin))
		auth.GET("/login-logs/:id", routes.OperationLogs.GetByID(model.LogLogin))
		auth.GET("/login-logs/export/csv", routes.OperationLogs.Export(model.LogLogin))

		// System configs
		auth.GET("/configs", routes.Configs.List)
		auth.GET("/configs/dictionaries", routes.Configs.Dictionaries)
		auth.POST("/configs", routes.Configs.Create)
		auth.PUT("/configs", routes.Configs.BatchUpdate)
		auth.PUT("/configs/:id", routes.Configs.Update)
		auth.DELETE("/configs/:id", routes.Configs.Delete)
		auth.POST("/configs/refresh", routes.Configs.Refresh)

		auth.GET("/dictionaries", routes.Dictionaries.List)
		auth.GET("/dictionaries/:id", routes.Dictionaries.GetByID)
		auth.POST("/dictionaries", routes.Dictionaries.Create)
		auth.PUT("/dictionaries/:id", routes.Dictionaries.Update)
		auth.DELETE("/dictionaries/:id", routes.Dictionaries.Delete)

		// Read-only operations. Queue mutations are deliberately not registered.
		auth.GET("/tasks", routes.Tasks.Overview)
		auth.GET("/tasks/failures", routes.Tasks.Failures)
	}
}
