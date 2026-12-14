package service

import (
	"strings"
	"testing"

	"github.com/kar1hsu/backplane/internal/setting"
)

func TestPasswordMinimumSettingValidation(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := t.Context()
	for _, item := range []struct{ typ, value string }{
		{"string", "8"}, {"int", "5"}, {"int", "73"}, {"int", "abc"},
	} {
		err := f.configs.Create(ctx, &CreateConfigRequest{
			Key: setting.PasswordMinLengthKey, Name: "密码最小长度", Type: item.typ, Value: item.value,
		})
		if err == nil {
			t.Fatalf("accepted invalid minimum: %+v", item)
		}
	}
	if err := f.configs.Create(ctx, &CreateConfigRequest{
		Key: setting.PasswordMinLengthKey, Name: "密码最小长度", Type: "int", Value: "6",
	}); err != nil {
		t.Fatal(err)
	}
	record, err := f.configs.repo.GetByKey(ctx, setting.PasswordMinLengthKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.configs.Update(ctx, record.ID, &UpdateConfigRequest{
		Name: record.Name, Type: "int", Value: "73", Revision: record.Revision,
	}); err == nil {
		t.Fatal("update accepted an impossible minimum")
	}
	if err := f.configs.BatchUpdate(ctx, []ConfigItem{{ID: record.ID, Key: record.Key, Value: ptr("0"), Revision: record.Revision}}); err == nil {
		t.Fatal("batch update accepted a minimum below the floor")
	}
	if err := f.configs.BatchUpdate(ctx, []ConfigItem{{ID: record.ID, Key: record.Key, Value: ptr("72"), Revision: record.Revision}}); err != nil {
		t.Fatal(err)
	}
	if err := f.users.checkPasswordLength(ctx, strings.Repeat("a", 71)); err == nil {
		t.Fatal("password ignored configured minimum")
	}
	if err := f.users.checkPasswordLength(ctx, strings.Repeat("a", 72)); err != nil {
		t.Fatalf("maximum-length valid password rejected: %v", err)
	}
}

func TestPasswordLengthCountsCharactersAndBcryptBytes(t *testing.T) {
	svc := setupServiceFixture(t).users
	for _, tt := range []struct {
		name, password string
		valid          bool
	}{
		{"below character floor", "密码太短", false},
		{"multibyte character floor", "密码长度足够", true},
		{"ASCII boundary", strings.Repeat("x", 72), true},
		{"ASCII over boundary", strings.Repeat("x", 73), false},
		{"multibyte boundary", strings.Repeat("密", 24), true},
		{"multibyte over boundary", strings.Repeat("密", 25), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.checkPasswordLength(t.Context(), tt.password)
			if (err == nil) != tt.valid {
				t.Fatalf("password validity = %t, want %t; error %v", err == nil, tt.valid, err)
			}
		})
	}
}
