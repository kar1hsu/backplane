package service

import (
	"errors"
	"testing"

	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
)

func TestCreateRoleWithMenusAppliesBothGrantChecks(t *testing.T) {
	f := setupPrivilegeFixture(t)
	ctx := t.Context()
	req := &CreateRoleRequest{Name: "Copy", Code: "copy", MenuIDs: []uint{f.menuA.ID}}
	checkRejected := func(op Operator, wantForbidden bool) {
		t.Helper()
		if err := f.roles.Create(ctx, op, req); err == nil || IsForbidden(err) != wantForbidden {
			t.Fatalf("Create() = %v, want rejection, forbidden = %v", err, wantForbidden)
		}
		if _, err := f.roles.roleRepo.GetByCode(ctx, req.Code); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("failed copy left a role, lookup error = %v", err)
		}
	}
	// Holding a menu doesn't imply permission to assign it to a new role.
	checkRejected(f.aliceOp(), true)
	if err := f.roles.SetAPIs(ctx, superAdmin, f.editorRole.ID, []RoleAPIItem{
		{Path: "/admin/roles/:id/menus", Method: "PUT"},
	}); err != nil {
		t.Fatal(err)
	}
	req.MenuIDs = []uint{f.menuB.ID}
	checkRejected(f.aliceOp(), true)
	req.MenuIDs = []uint{9999}
	checkRejected(superAdmin, false)

	api := model.SysAPI{Path: "/reports", Method: "GET"}
	f.mustCreate(t, &api)
	if err := f.db.Model(&f.menuA).Association("APIs").Replace(&api); err != nil {
		t.Fatal(err)
	}
	req.MenuIDs = []uint{f.menuA.ID, f.menuA.ID}
	req.Status = ptr(int8(0))
	if err := f.roles.Create(ctx, f.aliceOp(), req); err != nil {
		t.Fatal(err)
	}
	copyRole, err := f.roles.roleRepo.GetByCode(ctx, req.Code)
	if err != nil || copyRole.Status != 0 {
		t.Fatalf("disabled copy = %+v, %v", copyRole, err)
	}
	menus, err := f.roles.roleRepo.GetMenusByRoleID(ctx, copyRole.ID)
	if err != nil || len(menus) != 1 || menus[0].ID != f.menuA.ID {
		t.Fatalf("copied menus = %+v, %v", menus, err)
	}
	// Only menu bindings generate the new rules, independent of the source's
	// direct grant. They take effect when the role is enabled.
	if err := f.roles.Update(ctx, superAdmin, copyRole.ID, &UpdateRoleRequest{Revision: copyRole.Revision, Status: ptr(int8(1))}); err != nil {
		t.Fatal(err)
	}
	assertEnforced(t, f.enforcer, req.Code, api.Path, api.Method, true)
	assertEnforced(t, f.enforcer, req.Code, "/admin/roles/1/menus", "PUT", false)
	assertEnforced(t, f.enforcer, f.editorRole.Code, "/admin/roles/1/menus", "PUT", true)
	for _, code := range []string{"copy", model.SuperAdminRoleCode} {
		req.Code = code
		if err := f.roles.Create(ctx, superAdmin, req); err == nil {
			t.Errorf("accepted reserved or duplicate code %q", code)
		}
	}
}

func TestCreateRoleRollsBackOnPolicyFailure(t *testing.T) {
	f := setupServiceFixture(t)
	menu := model.SysMenu{Name: "Reports", APIs: []model.SysAPI{{Path: "/reports", Method: "GET"}}}
	f.mustCreate(t, &menu)
	if err := f.db.Exec(`CREATE TRIGGER reject_new_rule BEFORE INSERT ON casbin_rule
		BEGIN SELECT RAISE(ABORT, 'injected rule write failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	req := &CreateRoleRequest{Name: "Copy", Code: "copy", MenuIDs: []uint{menu.ID}}
	if err := f.roles.Create(t.Context(), superAdmin, req); err == nil {
		t.Fatal("created role despite policy failure")
	}
	for _, table := range []string{"sys_role", "sys_role_menu", "casbin_rule"} {
		var count int64
		if err := f.db.Table(table).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("%s after rollback = %d rows, %v", table, count, err)
		}
	}
	assertEnforced(t, f.enforcer, req.Code, "/reports", "GET", false)
}

func TestRolePreviewUsesAuthorizedActualRules(t *testing.T) {
	f := setupPrivilegeFixture(t)
	ctx := t.Context()
	menu := model.SysMenu{Name: "Reports", APIs: []model.SysAPI{{Path: "/reports", Method: "GET"}}}
	f.mustCreate(t, &menu)
	id := f.auditorRole.ID
	if err := setCurrentMenus(t, f.roles, superAdmin, id, []uint{menu.ID}); err != nil {
		t.Fatal(err)
	}
	preview, err := f.roles.Preview(ctx, f.aliceOp(), id)
	if err != nil || preview.APIRules != nil || len(preview.Menus) != 1 || len(preview.Menus[0].APIs) != 0 {
		t.Fatalf("restricted preview = %+v, %v", preview, err)
	}
	if err := f.roles.SetAPIs(ctx, superAdmin, f.editorRole.ID, []RoleAPIItem{
		{Path: "/admin/roles/:id/apis", Method: "GET"},
	}); err != nil {
		t.Fatal(err)
	}
	preview, err = f.roles.Preview(ctx, f.aliceOp(), id)
	if err != nil || len(preview.APIRules) != 1 || !preview.APIRules[0].MenuMatch || len(preview.Menus[0].APIs) != 0 {
		t.Fatalf("authorized preview = %+v, %v", preview, err)
	}
	direct := RoleAPIItem{Path: "/export", Method: "POST"}
	if err := f.roles.SetAPIs(ctx, superAdmin, id, []RoleAPIItem{direct}); err != nil {
		t.Fatal(err)
	}
	preview, err = f.roles.Preview(ctx, superAdmin, id)
	if err != nil || len(preview.APIRules) != 1 || preview.APIRules[0].MenuMatch || preview.APIRules[0].RoleAPIItem != direct {
		t.Fatalf("direct preview = %+v, %v", preview, err)
	}
	if err := f.roles.SetAPIs(ctx, superAdmin, id, nil); err != nil {
		t.Fatal(err)
	}
	preview, err = f.roles.Preview(ctx, superAdmin, id)
	if err != nil || preview.APIRules == nil || len(preview.APIRules) != 0 {
		t.Fatalf("empty preview = %+v, %v", preview, err)
	}
	if err := f.roles.Update(ctx, superAdmin, id, &UpdateRoleRequest{Revision: preview.Revision, Status: ptr(int8(0))}); err != nil {
		t.Fatal(err)
	}
	for _, roleID := range []uint{id, f.adminRole.ID} {
		preview, err = f.roles.Preview(ctx, superAdmin, roleID)
		if err != nil || preview.APIRules != nil {
			t.Fatalf("disabled/admin role preview = %+v, %v", preview, err)
		}
	}
}
