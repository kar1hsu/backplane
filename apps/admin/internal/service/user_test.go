package service

import (
	"errors"
	"testing"

	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
)

func TestUserEditRejectsStaleRolesAndProfile(t *testing.T) {
	f := setupPrivilegeFixture(t)
	ctx := t.Context()
	old := f.bob
	if err := f.users.Update(ctx, f.rootOp(), old.ID, &UpdateUserRequest{
		Revision: old.Revision, Phone: ptr("20000"), RoleIDs: []uint{f.editorRole.ID},
	}); err != nil {
		t.Fatal(err)
	}
	err := f.users.Update(ctx, f.rootOp(), old.ID, &UpdateUserRequest{
		Revision: old.Revision, Nickname: ptr("Bob"), Phone: ptr("10000"), RoleIDs: []uint{f.auditorRole.ID},
	})
	if !errors.Is(err, repository.ErrUserChanged) {
		t.Fatalf("stale update = %v", err)
	}
	// Also check the write-time guard in case another request commits after the read.
	err = f.users.userRepo.UpdateAtRevision(ctx, old.ID, old.Revision, map[string]any{"phone": "10000"})
	if !errors.Is(err, repository.ErrUserChanged) {
		t.Fatalf("racing write = %v", err)
	}
	user, err := f.users.GetByID(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if user.Phone != "20000" || user.Nickname != old.Nickname || user.Revision != old.Revision+1 ||
		len(user.Roles) != 1 || user.Roles[0].ID != f.editorRole.ID || user.TokenVersion != 1 {
		t.Fatalf("concurrent edit lost, phone=%s nickname=%s revision=%d roles=%v", user.Phone, user.Nickname, user.Revision, user.Roles)
	}
}

func TestUserListFiltersAndDisabledStatus(t *testing.T) {
	f := setupPrivilegeFixture(t)
	ctx := t.Context()
	err := f.users.Update(ctx, f.rootOp(), f.bob.ID, &UpdateUserRequest{
		Revision: f.bob.Revision, Status: ptr(int8(0)), Phone: ptr("1900123"),
	})
	if err != nil {
		t.Fatal(err)
	}
	filter := UserFilter{Username: "ob", Phone: "001", RoleID: f.auditorRole.ID, Status: ptr(int8(0))}
	users, total, err := f.users.List(ctx, 1, 10, filter)
	if err != nil || total != 1 || len(users) != 1 || users[0].ID != f.bob.ID || len(users[0].Roles) != 1 {
		t.Fatalf("users = %d / %d, err = %v", len(users), total, err)
	}
	for _, mismatch := range []UserFilter{
		{Username: "bob", RoleID: f.editorRole.ID},
		{Username: "bob", Status: ptr(int8(1))},
		{Phone: "000", RoleID: f.auditorRole.ID},
		{Username: "alice", Phone: "001"},
	} {
		if _, count, err := f.users.List(ctx, 1, 10, mismatch); err != nil || count != 0 {
			t.Fatalf("filter %+v returned %d users, err = %v", mismatch, count, err)
		}
	}
}

func TestUserListTreatsWildcardsAsText(t *testing.T) {
	f := setupPrivilegeFixture(t)
	user := model.SysUser{Username: "test_1!", Phone: "12%34"}
	f.mustCreate(t, &user)
	f.mustCreate(t, &model.SysUser{Username: "testA1!", Phone: "12334"})
	for _, filter := range []UserFilter{{Username: "test_1"}, {Username: "_1!"}, {Phone: "%"}} {
		rows, total, err := f.users.List(t.Context(), 1, 10, filter)
		if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != user.ID {
			t.Fatalf("filter %+v: total = %d, err = %v", filter, total, err)
		}
	}
}

func TestProfileEditAndLastLogin(t *testing.T) {
	f := setupLoginTest(t)
	ctx := t.Context()
	var user model.SysUser
	if err := f.db.Where("username = ?", "alice").First(&user).Error; err != nil {
		t.Fatal(err)
	}
	op := Operator{UserID: user.ID}
	if err := login(f.auth, "alice", "correct-password", "127.0.0.2"); err != nil {
		t.Fatal(err)
	}
	if err := login(f.auth, "alice", "wrong-password", "127.0.0.3"); err == nil {
		t.Fatal("unexpected login")
	}
	err := f.users.UpdateProfile(ctx, op, &UpdateProfileRequest{
		Revision: user.Revision, Nickname: ptr("Alice"), Avatar: ptr("https://example.org/avatar.png"),
	})
	if err != nil {
		t.Fatal(err)
	}
	current, err := f.users.GetProfile(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.LastLoginAt == nil || current.LastLoginIP != "127.0.0.2" || current.Nickname != "Alice" ||
		current.Avatar != "https://example.org/avatar.png" || current.Revision != user.Revision+1 || current.TokenVersion != 0 {
		t.Fatal("last successful login or updated profile not preserved")
	}
	change := ChangePasswordRequest{Revision: current.Revision, OldPassword: "wrong-password", NewPassword: "updated-password"}
	if err := f.users.ChangePassword(ctx, op, &change); err == nil {
		t.Fatal("accepted an incorrect current password")
	}
	change.OldPassword = "correct-password"
	if err := f.users.ChangePassword(ctx, op, &change); err != nil {
		t.Fatal(err)
	}
	updated, err := f.users.GetProfile(ctx, user.ID)
	if err != nil || updated.TokenVersion != 1 || updated.Revision != current.Revision+1 {
		t.Fatalf("password change did not update both versions: %v", err)
	}
	if err := login(f.auth, "alice", change.NewPassword, "127.0.0.2"); err != nil {
		t.Fatal(err)
	}
}
