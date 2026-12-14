package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kar1hsu/backplane/internal/model"
)

// Every change to what a menu grants must reach the Casbin rules of the roles
// holding it, without anyone re-saving the role.
func TestMenuChangesResyncRolePolicies(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := context.Background()
	role := model.SysRole{Name: "Editor", Code: "editor", Status: 1}
	readAPI := model.SysAPI{Path: "/admin/users", Method: "GET"}
	deleteAPI := model.SysAPI{Path: "/admin/users/:id", Method: "DELETE"}
	f.mustCreate(t, &role)
	f.mustCreate(t, &readAPI)
	f.mustCreate(t, &deleteAPI)
	menu := model.SysMenu{Name: "用户", Type: 2, Status: 1, Visible: 1, APIs: []model.SysAPI{readAPI}}
	f.mustCreate(t, &menu)
	if err := setCurrentMenus(t, f.roles, superAdmin, role.ID, []uint{menu.ID}); err != nil {
		t.Fatalf("SetMenus() error = %v", err)
	}
	menus := f.menus

	rebind := []uint{deleteAPI.ID}
	if err := menus.Update(ctx, superAdmin, menu.ID, &UpdateMenuRequest{Revision: menu.Revision, APIIDs: &rebind}); err != nil {
		t.Fatalf("Update(api_ids) error = %v", err)
	}
	assertEnforced(t, f.enforcer, "editor", "/admin/users", "GET", false)
	assertEnforced(t, f.enforcer, "editor", "/admin/users/7", "DELETE", true)

	if err := menus.Update(ctx, superAdmin, menu.ID, &UpdateMenuRequest{Revision: f.loadMenu(t, menu.ID).Revision, Status: ptr(int8(0))}); err != nil {
		t.Fatalf("Update(disable) error = %v", err)
	}
	assertEnforced(t, f.enforcer, "editor", "/admin/users/7", "DELETE", false)

	if err := menus.Update(ctx, superAdmin, menu.ID, &UpdateMenuRequest{Revision: f.loadMenu(t, menu.ID).Revision, Status: ptr(int8(1))}); err != nil {
		t.Fatalf("Update(enable) error = %v", err)
	}
	assertEnforced(t, f.enforcer, "editor", "/admin/users/7", "DELETE", true)

	if err := menus.Delete(ctx, menu.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	assertEnforced(t, f.enforcer, "editor", "/admin/users/7", "DELETE", false)
	if n := f.countRows(t, "sys_role_menu", "sys_menu_id = ?", menu.ID); n != 0 {
		t.Fatalf("sys_role_menu rows for the deleted menu = %d, want 0", n)
	}
}

func TestAPIChangesResyncRolePolicies(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := context.Background()
	role := model.SysRole{Name: "Editor", Code: "editor", Status: 1}
	api := model.SysAPI{Path: "/admin/reports", Method: "GET"}
	f.mustCreate(t, &role)
	f.mustCreate(t, &api)
	menu := model.SysMenu{Name: "报表", Type: 1, Status: 1, Visible: 1, APIs: []model.SysAPI{api}}
	f.mustCreate(t, &menu)
	if err := setCurrentMenus(t, f.roles, superAdmin, role.ID, []uint{menu.ID}); err != nil {
		t.Fatalf("SetMenus() error = %v", err)
	}
	apis := f.apis

	if err := f.db.Exec(`CREATE TRIGGER reject_api_rule BEFORE INSERT ON casbin_rule
		BEGIN SELECT RAISE(ABORT, 'injected rule write failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	if err := apis.Update(ctx, superAdmin, api.ID, &UpdateAPIRequest{Path: "/admin/stats", Method: "post"}); err == nil {
		t.Fatal("API update succeeded after the rule write failed")
	}
	stored, err := apis.GetByID(ctx, api.ID)
	if err != nil || stored.Path != api.Path || stored.Method != api.Method {
		t.Fatalf("API after rollback = %+v, error = %v", stored, err)
	}
	assertEnforced(t, f.enforcer, "editor", "/admin/reports", "GET", true)
	if err := f.db.Exec("DROP TRIGGER reject_api_rule").Error; err != nil {
		t.Fatal(err)
	}

	if err := apis.Update(ctx, superAdmin, api.ID, &UpdateAPIRequest{Path: "/admin/stats", Method: "post"}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	assertEnforced(t, f.enforcer, "editor", "/admin/reports", "GET", false)
	assertEnforced(t, f.enforcer, "editor", "/admin/stats", "POST", true)

	if err := apis.Delete(ctx, superAdmin, api.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	assertEnforced(t, f.enforcer, "editor", "/admin/stats", "POST", false)
	if n := f.countRows(t, "sys_menu_api", "sys_api_id = ?", api.ID); n != 0 {
		t.Fatalf("sys_menu_api rows for the deleted API = %d, want 0", n)
	}
}

// Association.Replace upserts the associated rows, so unknown IDs used to be
// inserted as blank roles, menus or APIs.
func TestUnknownIDsAreRejected(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := context.Background()
	role := model.SysRole{Name: "Editor", Code: "editor", Status: 1}
	f.mustCreate(t, &role)

	if err := setCurrentMenus(t, f.roles, superAdmin, role.ID, []uint{9000}); err == nil {
		t.Fatal("SetMenus() accepted an unknown menu ID")
	}
	if err := f.users.Create(ctx, superAdmin, &CreateUserRequest{Username: "bob", Password: "secret-pass", RoleIDs: []uint{8000}}); err == nil {
		t.Fatal("Create(user) accepted an unknown role ID")
	}
	if err := f.menus.Create(ctx, superAdmin, &CreateMenuRequest{Name: "M", APIIDs: []uint{7000}}); err == nil {
		t.Fatal("Create(menu) accepted an unknown API ID")
	}

	for table, want := range map[string]int64{"sys_menu": 0, "sys_role": 1, "sys_api": 0, "sys_user": 0} {
		if n := f.countRows(t, table, "1 = 1"); n != want {
			t.Fatalf("%s rows = %d, want %d", table, n, want)
		}
	}
}

func TestMenuParentValidation(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := context.Background()
	dir := model.SysMenu{Name: "目录", Type: 0, Status: 1, Visible: 1}
	f.mustCreate(t, &dir)
	page := model.SysMenu{Name: "页面", ParentID: dir.ID, Type: 1, Status: 1, Visible: 1}
	f.mustCreate(t, &page)
	button := model.SysMenu{Name: "按钮", ParentID: page.ID, Type: 2, Status: 1, Visible: 1}
	f.mustCreate(t, &button)
	svc := f.menus

	tests := []struct {
		name     string
		id       uint
		parentID uint
		wantErr  bool
	}{
		{name: "self", id: dir.ID, parentID: dir.ID, wantErr: true},
		{name: "descendant", id: dir.ID, parentID: page.ID, wantErr: true},
		{name: "button", id: page.ID, parentID: button.ID, wantErr: true},
		{name: "missing", id: page.ID, parentID: 9999, wantErr: true},
		{name: "root", id: page.ID, parentID: 0},
		{name: "directory", id: page.ID, parentID: dir.ID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.Update(ctx, superAdmin, tt.id, &UpdateMenuRequest{Revision: f.loadMenu(t, tt.id).Revision, ParentID: ptr(tt.parentID)})
			if (err != nil) != tt.wantErr {
				t.Fatalf("Update(parent %d) error = %v, wantErr %v", tt.parentID, err, tt.wantErr)
			}
		})
	}
}

func TestMenuUpdateOnlyTouchesSentFields(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := context.Background()
	menu := model.SysMenu{Name: "用户", Type: 1, Sort: 5, Icon: "User", Status: 1, Visible: 1}
	f.mustCreate(t, &menu)
	svc := f.menus

	if err := svc.Update(ctx, superAdmin, menu.ID, &UpdateMenuRequest{Revision: menu.Revision, Name: ptr("用户管理")}); err != nil {
		t.Fatalf("Update(name) error = %v", err)
	}
	got := f.loadMenu(t, menu.ID)
	if got.Name != "用户管理" || got.Type != 1 || got.Sort != 5 || got.Status != 1 || got.Visible != 1 || got.Icon != "User" {
		t.Fatalf("menu after a name-only update = %+v", got)
	}

	if err := svc.Update(ctx, superAdmin, menu.ID, &UpdateMenuRequest{Revision: got.Revision, Icon: ptr("")}); err != nil {
		t.Fatalf("Update(clear icon) error = %v", err)
	}
	if got := f.loadMenu(t, menu.ID); got.Icon != "" {
		t.Fatalf("icon = %q, want cleared", got.Icon)
	}
}

// Status and visible have a column default of 1, which GORM's Create used to
// apply over an explicit 0.
func TestCreateKeepsDisabledStatus(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := context.Background()
	disabled := ptr(int8(0))

	if err := f.roles.Create(ctx, superAdmin, &CreateRoleRequest{Name: "R", Code: "r", Status: disabled}); err != nil {
		t.Fatalf("Create(role) error = %v", err)
	}
	if err := f.users.Create(ctx, superAdmin, &CreateUserRequest{Username: "u", Password: "secret-pass", Status: disabled}); err != nil {
		t.Fatalf("Create(user) error = %v", err)
	}
	if err := f.menus.Create(ctx, superAdmin, &CreateMenuRequest{Name: "M", Type: 1, Visible: disabled, Status: disabled}); err != nil {
		t.Fatalf("Create(menu) error = %v", err)
	}

	var role model.SysRole
	var user model.SysUser
	var menu model.SysMenu
	f.db.Where("code = ?", "r").First(&role)
	f.db.Where("username = ?", "u").First(&user)
	f.db.Where("name = ?", "M").First(&menu)
	if role.Status != 0 || user.Status != 0 || menu.Status != 0 || menu.Visible != 0 {
		t.Fatalf("statuses role=%d user=%d menu=%d/%d, want all 0", role.Status, user.Status, menu.Status, menu.Visible)
	}
}

func TestRoleDeleteRemovesUserAssignments(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := context.Background()
	role := model.SysRole{Name: "Editor", Code: "editor", Status: 1}
	f.mustCreate(t, &role)
	f.mustCreate(t, &model.SysUser{Username: "alice", Password: "x", Status: 1, Roles: []model.SysRole{role}})

	if err := f.roles.Delete(ctx, superAdmin, role.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if n := f.countRows(t, "sys_user_role", "sys_role_id = ?", role.ID); n != 0 {
		t.Fatalf("sys_user_role rows = %d, want 0", n)
	}
}

func TestUserUpdateWritesOnlyChangedColumns(t *testing.T) {
	f := setupPrivilegeFixture(t)
	ctx := context.Background()
	if err := f.db.Model(&model.SysUser{}).Where("id = ?", f.bob.ID).Updates(map[string]interface{}{"nickname": "Bob", "email": "bob@example.com"}).Error; err != nil {
		t.Fatalf("seed bob: %v", err)
	}

	if err := f.users.Update(ctx, f.rootOp(), f.bob.ID, &UpdateUserRequest{Revision: f.bob.Revision, Email: ptr("")}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	var bob model.SysUser
	f.db.First(&bob, f.bob.ID)
	if bob.Email != "" || bob.Nickname != "Bob" || bob.Password != "x" || bob.TokenVersion != 0 {
		t.Fatalf("bob after clearing email = %+v", bob)
	}
}

func TestRefreshConfigRemovesOnlyConfirmedMissingKeys(t *testing.T) {
	svc := setupServiceFixture(t).configs
	const key = "site.cached"
	if err := svc.cache.Set(key, "cached"); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := svc.Refresh(ctx, key); !errors.Is(err, context.Canceled) {
		t.Fatalf("refresh with canceled query: %v", err)
	}
	if value, hit := svc.cache.Get(key); !hit || value != "cached" {
		t.Fatalf("cached value after failed query: %q, present %v", value, hit)
	}

	if err := svc.Refresh(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	if _, hit := svc.cache.Get(key); hit {
		t.Fatal("missing key remained in the cache after refresh")
	}
}

func TestConfigValueValidation(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := context.Background()
	retain := model.SysConfig{Key: "log.operation_retain_days", Name: "保留天数", Type: "int", Value: "30", Enabled: true, Editable: true, Builtin: true}
	locked := model.SysConfig{Key: "site.locked", Name: "锁定", Type: "string", Value: "a", Enabled: true, Editable: true}
	f.mustCreate(t, &retain)
	f.mustCreate(t, &locked)
	if err := f.db.Model(&locked).Update("editable", false).Error; err != nil {
		t.Fatalf("lock config: %v", err)
	}
	svc := f.configs

	tests := []struct {
		name    string
		run     func() error
		wantErr bool
	}{
		{name: "int config with text", wantErr: true, run: func() error {
			return svc.BatchUpdate(ctx, []ConfigItem{{ID: retain.ID, Key: retain.Key, Value: ptr("30天"), Revision: retain.Revision}})
		}},
		{name: "unknown key", wantErr: true, run: func() error {
			return svc.BatchUpdate(ctx, []ConfigItem{{ID: retain.ID, Key: "no.such.key", Value: ptr("1"), Revision: 1}})
		}},
		{name: "non-editable config", wantErr: true, run: func() error {
			return svc.BatchUpdate(ctx, []ConfigItem{{ID: locked.ID, Key: locked.Key, Value: ptr("b"), Revision: locked.Revision}})
		}},
		{name: "builtin type change", wantErr: true, run: func() error {
			return svc.Update(ctx, retain.ID, &UpdateConfigRequest{Name: "保留天数", Type: "string", Value: "30", Revision: retain.Revision})
		}},
		{name: "re-saving a non-editable value", run: func() error {
			return svc.BatchUpdate(ctx, []ConfigItem{{ID: locked.ID, Key: locked.Key, Value: ptr("a"), Revision: locked.Revision}})
		}},
		{name: "valid int without type keeps type", run: func() error {
			return svc.Update(ctx, retain.ID, &UpdateConfigRequest{Name: "保留天数", Value: "7", Revision: retain.Revision})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.run(); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	var got model.SysConfig
	f.db.First(&got, retain.ID)
	if got.Type != "int" || got.Value != "7" {
		t.Fatalf("retain config = type %q value %q, want int 7", got.Type, got.Value)
	}
	if value, ok := svc.cache.Get(retain.Key); !ok || value != "7" {
		t.Fatalf("cached retain config after update = %q, present %v, want 7", value, ok)
	}
	if err := svc.BatchUpdate(ctx, []ConfigItem{{ID: retain.ID, Key: retain.Key, Value: ptr("14"), Revision: got.Revision}}); err != nil {
		t.Fatal(err)
	}
	if value, ok := svc.cache.Get(retain.Key); !ok || value != "14" {
		t.Fatalf("cached retain config after batch update = %q, present %v, want 14", value, ok)
	}
}

func (f *serviceFixture) loadMenu(t *testing.T, id uint) *model.SysMenu {
	t.Helper()
	menu, err := f.menus.GetByID(context.Background(), id)
	if err != nil {
		t.Fatalf("load menu: %v", err)
	}
	return menu
}

func (f *serviceFixture) countRows(t *testing.T, table, where string, args ...interface{}) int64 {
	t.Helper()
	var n int64
	if err := f.db.Table(table).Where(where, args...).Count(&n).Error; err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}
