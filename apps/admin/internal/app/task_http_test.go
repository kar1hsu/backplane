package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kar1hsu/backplane/internal/password"
	"gorm.io/gorm"
)

// Permissions are assigned through the role API used by the UI. This exercises
// ordinary users with production authentication, RBAC, and SQL migrations.
func checkTaskPermissions(t *testing.T, db *gorm.DB, server *httptest.Server, ungrantedToken string) {
	t.Helper()
	adminToken := loginAdminIntegration(t, server, "admin")
	hash, err := password.Hash(integrationPassword)
	if err != nil {
		t.Fatal(err)
	}
	operator := createAdminFixture(t, db, "task_operator", hash)
	grantAdminMenus(t, server, adminToken, operator.role.ID, []uint{adminMenuID(t, db, "ops:task:read")})
	operatorToken := loginAdminIntegration(t, server, operator.user.Username)
	for _, path := range []string{"/admin/tasks", "/admin/tasks/failures?queue=low"} {
		requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, path, "", ""), http.StatusUnauthorized, http.StatusUnauthorized)
		requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, path, ungrantedToken, ""), http.StatusForbidden, http.StatusForbidden)
		requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, path, operatorToken, ""), http.StatusOK, 0)
	}
	menus := requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, "/admin/menus/user", operatorToken, ""), http.StatusOK, 0)
	if !strings.Contains(string(menus), "/ops/tasks") {
		t.Fatalf("ordinary operator cannot see task menu: %s", menus)
	}
	permissions := requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, "/admin/permissions", operatorToken, ""), http.StatusOK, 0)
	if !strings.Contains(string(permissions), "ops:task:read") {
		t.Fatalf("operator permissions = %s", permissions)
	}
	requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, "/admin/tasks/failures?queue=low&state=archived", operatorToken, ""), http.StatusOK, 0)
	requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, "/admin/tasks/failures?queue=low&state=invalid", operatorToken, ""), http.StatusOK, 10001)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		res := adminIntegrationRequest(t, server, method, "/admin/tasks", operatorToken, `{}`)
		if res.status != http.StatusNotFound {
			t.Fatalf("task monitor mutation %s returned %d", method, res.status)
		}
	}
}
