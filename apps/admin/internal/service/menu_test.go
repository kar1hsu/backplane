package service

import (
	"errors"
	"testing"

	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
)

func TestMenuWithChildrenCannotBecomeButton(t *testing.T) {
	f := setupServiceFixture(t)
	dir := model.SysMenu{Name: "系统管理", Type: 0}
	f.mustCreate(t, &dir)
	page := model.SysMenu{Name: "用户管理", Type: 1, ParentID: dir.ID}
	f.mustCreate(t, &page)
	button := model.SysMenu{Name: "编辑", Type: 2, ParentID: page.ID}
	f.mustCreate(t, &button)

	for _, parent := range []model.SysMenu{dir, page} {
		req := UpdateMenuRequest{Revision: parent.Revision, Type: ptr(int8(2)), Name: ptr("改为按钮")}
		if err := f.menus.Update(t.Context(), superAdmin, parent.ID, &req); err == nil {
			t.Fatalf("converted %q to a button despite its children", parent.Name)
		}
		if got := f.loadMenu(t, parent.ID); got.Type != parent.Type || got.Name != parent.Name {
			t.Fatalf("parent changed after rejection: %+v", got)
		}
	}

	if err := f.menus.Update(t.Context(), superAdmin, button.ID, &UpdateMenuRequest{Revision: button.Revision, ParentID: &dir.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.menus.Update(t.Context(), superAdmin, page.ID, &UpdateMenuRequest{Revision: page.Revision, Type: ptr(int8(2))}); err != nil {
		t.Fatalf("convert leaf to button: %v", err)
	}
	if got := f.loadMenu(t, page.ID); got.Type != 2 {
		t.Fatalf("leaf type = %d, want 2", got.Type)
	}
}

func TestMenuDetailPreservesAndClearsAPIs(t *testing.T) {
	f := setupServiceFixture(t)
	api := model.SysAPI{Path: "/admin/reports", Method: "GET"}
	f.mustCreate(t, &api)
	if err := f.menus.Create(t.Context(), superAdmin, &CreateMenuRequest{
		Name: "报表", Type: 1, APIIDs: []uint{api.ID},
	}); err != nil {
		t.Fatal(err)
	}
	tree, err := f.menus.GetTree(t.Context())
	if err != nil || len(tree) != 1 {
		t.Fatalf("menu tree = %+v, err = %v", tree, err)
	}
	id := tree[0].ID
	if err := f.menus.Update(t.Context(), superAdmin, id, &UpdateMenuRequest{Revision: tree[0].Revision, Name: ptr("统计报表")}); err != nil {
		t.Fatal(err)
	}
	if got := f.loadMenu(t, id); got.Name != "统计报表" || len(got.APIs) != 1 || got.APIs[0].ID != api.ID {
		t.Fatalf("expected original API after renaming, got %+v", got)
	}
	if err := f.menus.Update(t.Context(), superAdmin, id, &UpdateMenuRequest{Revision: f.loadMenu(t, id).Revision, APIIDs: &[]uint{}}); err != nil {
		t.Fatal(err)
	}
	if err := f.menus.Update(t.Context(), superAdmin, id, &UpdateMenuRequest{Revision: 2, APIIDs: &[]uint{api.ID}}); !errors.Is(err, repository.ErrMenuChanged) {
		t.Fatalf("overwrote API-only change with a stale edit: %v", err)
	}
	if got := f.loadMenu(t, id); got.Revision != 3 || len(got.APIs) != 0 {
		t.Fatalf("after clearing bindings, APIs = %+v", got.APIs)
	}
}
