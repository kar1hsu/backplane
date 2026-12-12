package repository

import (
	"context"
	"errors"
	"time"

	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"gorm.io/gorm"
)

type UserRepo struct {
	sharedrepo.BaseRepo[model.SysUser]
}

func NewUserRepo(db *gorm.DB) *UserRepo {
	return &UserRepo{BaseRepo: sharedrepo.NewBase[model.SysUser](db)}
}

// GetByID overrides the generic version to preload Roles.
func (d *UserRepo) GetByID(ctx context.Context, id uint) (*model.SysUser, error) {
	return d.BaseRepo.GetByID(ctx, id, "Roles")
}

func (d *UserRepo) GetByUsername(ctx context.Context, username string) (*model.SysUser, error) {
	var user model.SysUser
	if err := d.DB(ctx).Preload("Roles").Where("username = ?", username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// AuthState is what AdminAuth needs to authorize a request: the live session
// version, the account status and the codes of the user's enabled roles.
type AuthState struct {
	TokenVersion int
	Status       int8
	RoleCodes    []string
}

// GetAuthState loads the user's current auth state from the DB, so revoked
// sessions, disabled accounts and disabled or deleted roles take effect at once
// instead of trusting whatever was true when the token was issued.
func (d *UserRepo) GetAuthState(ctx context.Context, id uint) (*AuthState, error) {
	var user model.SysUser
	if err := d.DB(ctx).Select("id", "status", "token_version").First(&user, id).Error; err != nil {
		return nil, err
	}
	var codes []string
	if err := d.DB(ctx).Model(&model.SysRole{}).
		Joins("JOIN sys_user_role ON sys_user_role.sys_role_id = sys_role.id").
		Where("sys_user_role.sys_user_id = ? AND sys_role.status = ?", id, 1).
		Pluck("sys_role.code", &codes).Error; err != nil {
		return nil, err
	}
	return &AuthState{TokenVersion: user.TokenVersion, Status: user.Status, RoleCodes: codes}, nil
}

var ErrUserChanged = errors.New("用户资料已变更，请重新加载后再试")

// UpdateAtRevision guards both user fields and role changes in the same transaction.
func (d *UserRepo) UpdateAtRevision(ctx context.Context, id uint, revision int64, values map[string]any) error {
	if len(values) == 0 {
		return nil
	}
	values["revision"] = gorm.Expr("revision + 1")
	res := d.DB(ctx).Model(&model.SysUser{}).Where("id = ? AND revision = ?", id, revision).Updates(values)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrUserChanged
	}
	return nil
}

// Successful logins are independent of edits and don't invalidate open forms.
func (d *UserRepo) RecordLogin(ctx context.Context, id uint, ip string) error {
	return d.DB(ctx).Model(&model.SysUser{}).Where("id = ?", id).
		UpdateColumns(map[string]any{"last_login_at": time.Now(), "last_login_ip": ip}).Error
}

func (d *UserRepo) DisableOnCreate(ctx context.Context, id uint) error {
	return d.DB(ctx).Model(&model.SysUser{}).Where("id = ?", id).UpdateColumn("status", 0).Error
}

// Delete soft-deletes the user, clears its role associations (sys_user_role),
// and mangles the username so the unique index is freed — letting the same
// username be reused later. The soft-deleted row is kept for audit.
func (d *UserRepo) Delete(ctx context.Context, id uint) error {
	return d.Transaction(ctx, func(ctx context.Context) error {
		if err := d.DB(ctx).Model(&model.SysUser{}).Where("id = ?", id).
			Update("username", gorm.Expr("CONCAT('del#', id, '#', SUBSTR(username, 1, 40))")).Error; err != nil {
			return err
		}
		return d.DB(ctx).Select("Roles").Delete(&model.SysUser{ID: id}).Error
	})
}

func (d *UserRepo) SetRoles(ctx context.Context, userID uint, roleIDs []uint) error {
	user := &model.SysUser{ID: userID}
	var roles []model.SysRole
	for _, id := range roleIDs {
		roles = append(roles, model.SysRole{ID: id})
	}
	return d.DB(ctx).Model(user).Association("Roles").Replace(roles)
}
