package service

import (
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
)

func TestMetadataUpdatesKeepRulesAndPermissionCache(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := t.Context()
	role := model.SysRole{Name: "Editor", Code: "editor"}
	api := model.SysAPI{Path: "/reports", Method: "GET"}
	f.mustCreate(t, &role)
	f.mustCreate(t, &api)
	menu := model.SysMenu{Name: "Reports", Permission: "reports:read", APIs: []model.SysAPI{api}}
	f.mustCreate(t, &menu)
	if err := setCurrentMenus(t, f.roles, superAdmin, role.ID, []uint{menu.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.roles.SetAPIs(ctx, superAdmin, role.ID, []RoleAPIItem{{Path: "/direct", Method: "GET"}}); err != nil {
		t.Fatal(err)
	}
	cache := f.roles.policies.cache
	if err := cache.SetUserPermissions(1, []string{"reports:read"}); err != nil {
		t.Fatal(err)
	}
	snapshot := f.enforcer.Enforcer
	if err := f.menus.Update(ctx, superAdmin, menu.ID, &UpdateMenuRequest{Revision: menu.Revision,
		Name: ptr("Activity"), Status: ptr(int8(1)), Permission: ptr("reports:read"), APIIDs: ptr([]uint{api.ID}),
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.apis.Update(ctx, superAdmin, api.ID, &UpdateAPIRequest{
		Path: "/reports", Method: "get", Description: "Activity reports",
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.roles.Update(ctx, superAdmin, role.ID, &UpdateRoleRequest{Revision: role.Revision, Name: ptr("Report editor"), Status: ptr(int8(1))}); err != nil {
		t.Fatal(err)
	}
	if snapshot != f.enforcer.Enforcer {
		t.Fatal("display-only updates replaced the policy snapshot")
	}
	if _, ok := cache.GetUserPermissions(1); !ok {
		t.Fatal("display-only updates evicted the permission cache")
	}
	assertEnforced(t, f.enforcer, role.Code, "/direct", "GET", true)

	if err := f.menus.Update(ctx, superAdmin, menu.ID, &UpdateMenuRequest{Revision: f.loadMenu(t, menu.ID).Revision, Permission: ptr("reports:list")}); err != nil {
		t.Fatal(err)
	}
	if snapshot != f.enforcer.Enforcer {
		t.Fatal("button permission update replaced the policy snapshot")
	}
	if _, ok := cache.GetUserPermissions(1); ok {
		t.Fatal("button permission update kept the cached permission")
	}
}

func TestRoleAndAPIInputLimits(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := t.Context()
	validPath := "/" + strings.Repeat("字", 254)
	api := &CreateAPIRequest{Path: validPath, Method: "get"}
	if err := binding.Validator.ValidateStruct(api); err != nil {
		t.Fatal(err)
	}
	if err := f.apis.Create(ctx, superAdmin, api); err != nil {
		t.Fatal(err)
	}
	var stored model.SysAPI
	f.mustCreate(t, &model.SysRole{Name: "Editor", Code: "editor"})
	role, err := f.roles.roleRepo.GetByCode(ctx, "editor")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.Where("path = ? AND method = ?", validPath, "GET").First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	api.Path += "字"
	update := &UpdateAPIRequest{Path: api.Path}
	direct := &SetRoleAPIsRequest{APIs: []RoleAPIItem{{Path: api.Path, Method: "GET"}}}
	roleReq := &CreateRoleRequest{Name: "Long", Code: strings.Repeat("a", 65)}
	for _, req := range []any{api, update, direct, roleReq} {
		if err := binding.Validator.ValidateStruct(req); err == nil {
			t.Errorf("binding accepted invalid %T", req)
		}
	}
	for name, err := range map[string]error{
		"API create":    f.apis.Create(ctx, superAdmin, api),
		"API update":    f.apis.Update(ctx, superAdmin, stored.ID, update),
		"direct path":   f.roles.SetAPIs(ctx, superAdmin, role.ID, direct.APIs),
		"direct method": f.roles.SetAPIs(ctx, superAdmin, role.ID, []RoleAPIItem{{Path: "/test", Method: "TRACE"}}),
		"role code":     f.roles.Create(ctx, superAdmin, roleReq),
	} {
		if err == nil {
			t.Errorf("%s accepted invalid input", name)
		}
	}
	if err := f.roles.SetAPIs(ctx, superAdmin, role.ID, []RoleAPIItem{
		{Path: validPath, Method: "get"}, {Path: "*", Method: "post"},
	}); err != nil {
		t.Fatal(err)
	}
	assertEnforced(t, f.enforcer, role.Code, validPath, "GET", true)
	assertEnforced(t, f.enforcer, role.Code, "/example", "POST", true)
}

func TestUserMenuAndPermissionQueriesUseEnabledRoles(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := t.Context()
	menu := model.SysMenu{Name: "Reports", Type: 1, APIs: []model.SysAPI{{Path: "/reports", Method: "GET"}}}
	button := model.SysMenu{Name: "Export", Type: 2, Permission: "reports:export"}
	private := model.SysMenu{Name: "Private", Type: 1, Permission: "private:read"}
	for _, item := range []*model.SysMenu{&menu, &button, &private} {
		f.mustCreate(t, item)
	}
	first := model.SysRole{Name: "First", Code: "first", Menus: []model.SysMenu{menu, button}}
	second := model.SysRole{Name: "Second", Code: "second", Menus: []model.SysMenu{button}}
	disabled := model.SysRole{Name: "Disabled", Code: "disabled", Menus: []model.SysMenu{private}}
	for _, role := range []*model.SysRole{&first, &second, &disabled} {
		f.mustCreate(t, role)
	}
	if err := f.db.Model(&disabled).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	user := model.SysUser{Username: "reader", Password: "x", Roles: []model.SysRole{first, second, disabled}}
	f.mustCreate(t, &user)
	menus, err := f.menus.GetUserMenuTree(ctx, user.ID)
	if err != nil || len(menus) != 1 || menus[0].ID != menu.ID || len(menus[0].APIs) != 1 {
		t.Fatalf("user menu tree = %+v, error = %v", menus, err)
	}

	queries := make(map[string]int)
	if err := f.db.Callback().Query().Before("gorm:query").Register("test:permission_queries", func(db *gorm.DB) {
		queries[db.Statement.Table]++
	}); err != nil {
		t.Fatal(err)
	}
	permissions, err := f.menus.GetUserPermissions(ctx, user.ID)
	if err != nil || !slices.Equal(permissions, []string{"reports:export"}) {
		t.Fatalf("permissions = %v, error = %v", permissions, err)
	}
	if queries["sys_role_menu"] != 1 || queries["sys_menu"] != 1 || queries["sys_menu_api"] != 0 || queries["sys_api"] != 0 {
		t.Fatalf("permission queries = %v", queries)
	}
}
