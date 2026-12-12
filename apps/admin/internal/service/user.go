package service

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/kar1hsu/backplane/apps/admin/internal/audit"
	"github.com/kar1hsu/backplane/apps/admin/internal/cache"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/password"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
	"gorm.io/gorm"
)

// minPasswordFloor matches the binding tags below; security.password_min_length
// can only raise it.
const minPasswordFloor = 6

// bcrypt accepts at most 72 bytes, including multibyte password characters.
const maxPasswordBytes = 72

type UserService struct {
	userRepo *repository.UserRepo
	roleRepo *repository.RoleRepo
	settings *setting.Reader
	cache    *cache.Cache
}

func NewUserService(userRepo *repository.UserRepo, roleRepo *repository.RoleRepo, settings *setting.Reader, cache *cache.Cache) *UserService {
	return &UserService{userRepo: userRepo, roleRepo: roleRepo, settings: settings, cache: cache}
}

type CreateUserRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required,min=6,max=72"`
	Nickname string `json:"nickname"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Status   *int8  `json:"status" binding:"omitempty,oneof=0 1"`
	RoleIDs  []uint `json:"role_ids"`
}

// UpdateUserRequest: nil fields are left unchanged; a non-nil empty string
// clears the field.
type UpdateUserRequest struct {
	Revision int64   `json:"revision" binding:"min=1"`
	Nickname *string `json:"nickname"`
	Email    *string `json:"email"`
	Phone    *string `json:"phone"`
	Avatar   *string `json:"avatar"`
	Status   *int8   `json:"status" binding:"omitempty,oneof=0 1"`
	Password string  `json:"password" binding:"omitempty,min=6,max=72"`
	RoleIDs  []uint  `json:"role_ids"`
}

func (s *UserService) Create(ctx context.Context, op Operator, req *CreateUserRequest) error {
	if err := s.checkPasswordLength(ctx, req.Password); err != nil {
		return err
	}
	roles, err := s.loadRoles(ctx, req.RoleIDs)
	if err != nil {
		return err
	}
	if hasSuperAdminRole(roles) && !op.IsSuperAdmin() {
		return forbidden("只有超级管理员可以分配超级管理员角色")
	}

	_, err = s.userRepo.GetByUsername(ctx, req.Username)
	if err == nil {
		return errors.New("用户名已存在")
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err // 真实 DB 错误，不当作"可创建"
	}

	hashed, err := password.Hash(req.Password)
	if err != nil {
		return errors.New("密码加密失败")
	}

	status := int8(1)
	if req.Status != nil {
		status = *req.Status
	}

	user := &model.SysUser{
		Username: req.Username,
		Password: hashed,
		Nickname: req.Nickname,
		Email:    req.Email,
		Phone:    req.Phone,
		Status:   status,
	}

	// 创建用户 + 分配角色 在同一事务内（中途失败整体回滚）
	return s.userRepo.Transaction(ctx, func(ctx context.Context) error {
		if err := s.userRepo.Create(ctx, user); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return errors.New("用户名已存在") // 唯一索引兜底（堵 TOCTOU 竞态）
			}
			return err
		}
		if status == 0 {
			// Create skips zero values on columns with a default (status has
			// default:1), so a disabled user would be stored as enabled.
			if err := s.userRepo.DisableOnCreate(ctx, user.ID); err != nil {
				return err
			}
		}
		if len(roles) > 0 {
			return s.userRepo.SetRoles(ctx, user.ID, uniqueIDs(req.RoleIDs))
		}
		return nil
	})
}

func (s *UserService) GetByID(ctx context.Context, id uint) (*model.SysUser, error) {
	return s.userRepo.GetByID(ctx, id)
}

func (s *UserService) Update(ctx context.Context, op Operator, id uint, req *UpdateUserRequest) error {
	user, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return notFoundOr(err, "用户不存在")
	}
	if hasSuperAdminRole(user.Roles) && !op.IsSuperAdmin() {
		return forbidden("只有超级管理员可以修改超级管理员账号")
	}
	return s.updateUser(ctx, op, user, req)
}

func (s *UserService) updateUser(ctx context.Context, op Operator, user *model.SysUser, req *UpdateUserRequest) error {
	id := user.ID
	if req.Revision != user.Revision {
		return repository.ErrUserChanged
	}
	// Identical role sets and status values must not revoke sessions.
	statusChanged := req.Status != nil && *req.Status != user.Status
	rolesChanged := false
	if req.RoleIDs != nil {
		newRoles, err := s.loadRoles(ctx, req.RoleIDs)
		if err != nil {
			return err
		}
		currentIDs := make([]uint, 0, len(user.Roles))
		for _, r := range user.Roles {
			currentIDs = append(currentIDs, r.ID)
		}
		rolesChanged = !sameIDs(currentIDs, req.RoleIDs)
		audit.Add(ctx, "角色 ID", currentIDs, req.RoleIDs)
		if rolesChanged && hasSuperAdminRole(newRoles) && !op.IsSuperAdmin() {
			return forbidden("只有超级管理员可以分配超级管理员角色")
		}
	}
	if id == op.UserID && (statusChanged || rolesChanged) {
		return forbidden("不能修改自己的状态或角色")
	}
	if req.Password != "" {
		if err := s.checkPasswordLength(ctx, req.Password); err != nil {
			return err
		}
	}

	// Write only what this request changes, so a concurrent edit (say, a
	// password reset) is not overwritten with the stale row read above.
	audit.Changed(ctx, "昵称", user.Nickname, req.Nickname)
	audit.Changed(ctx, "邮箱", user.Email, req.Email)
	audit.Changed(ctx, "手机号", user.Phone, req.Phone)
	audit.Changed(ctx, "头像", user.Avatar, req.Avatar)
	audit.Changed(ctx, "状态", user.Status, req.Status)
	columns := make(map[string]interface{})
	for column, value := range map[string]*string{
		"nickname": req.Nickname, "email": req.Email, "phone": req.Phone, "avatar": req.Avatar,
	} {
		if value != nil {
			columns[column] = *value
		}
	}
	if statusChanged {
		columns["status"] = *req.Status
	}
	if req.Password != "" {
		hashed, err := password.Hash(req.Password)
		if err != nil {
			return errors.New("密码加密失败")
		}
		columns["password"] = hashed
		audit.Add(ctx, "密码", "***", "已修改（脱敏）")
	}
	// 改密 / 改状态 / 改角色都使该用户已签发的 token 失效（会话撤销）
	if req.Password != "" || statusChanged || rolesChanged {
		columns["token_version"] = gorm.Expr("token_version + 1")
	}

	if err := s.userRepo.Transaction(ctx, func(ctx context.Context) error {
		if err := s.userRepo.UpdateAtRevision(ctx, id, req.Revision, columns); err != nil {
			return err
		}
		if rolesChanged {
			return s.userRepo.SetRoles(ctx, id, uniqueIDs(req.RoleIDs))
		}
		return nil
	}); err != nil {
		return err
	}
	if rolesChanged {
		s.cache.ClearUserPermissions(id)
	}
	return nil
}

func (s *UserService) Delete(ctx context.Context, id, currentUserID uint) error {
	if id == currentUserID {
		return forbidden("不能删除当前登录用户")
	}
	user, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return notFoundOr(err, "用户不存在")
	}
	if hasSuperAdminRole(user.Roles) {
		return forbidden("不能删除超级管理员")
	}
	return s.userRepo.Delete(ctx, id)
}

// loadRoles resolves role IDs and rejects unknown ones, which GORM's
// Association.Replace would otherwise insert as blank roles.
func (s *UserService) loadRoles(ctx context.Context, ids []uint) ([]model.SysRole, error) {
	ids = uniqueIDs(ids)
	roles, err := s.roleRepo.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	if len(roles) != len(ids) {
		return nil, errors.New("角色不存在")
	}
	return roles, nil
}

func (s *UserService) checkPasswordLength(ctx context.Context, password string) error {
	if len(password) > maxPasswordBytes {
		return fmt.Errorf("密码不能超过 %d 字节", maxPasswordBytes)
	}
	minLen := s.settings.GetInt(ctx, setting.PasswordMinLengthKey)
	if minLen < minPasswordFloor {
		minLen = minPasswordFloor
	}
	if utf8.RuneCountInString(password) < minLen {
		return fmt.Errorf("密码长度不能少于 %d 位", minLen)
	}
	return nil
}

type UserFilter struct {
	Username string `form:"username" binding:"max=64"`
	Phone    string `form:"phone" binding:"max=20"`
	Status   *int8  `form:"status" binding:"omitempty,oneof=0 1"`
	RoleID   uint   `form:"role_id"`
}

func (s *UserService) List(ctx context.Context, page, pageSize int, filter UserFilter) ([]model.SysUser, int64, error) {
	q := &sharedrepo.QueryOptions{
		Order:    []string{"id DESC"},
		Preloads: []string{"Roles"},
	}
	for field, text := range map[string]string{"username": filter.Username, "phone": filter.Phone} {
		if text != "" {
			q.Conds = append(q.Conds, sharedrepo.Cond{
				Query: field + " LIKE ? ESCAPE '!'",
				Args:  []any{"%" + escapeLikeText(text) + "%"},
			})
		}
	}
	if filter.Status != nil {
		q.Where = map[string]any{"status": *filter.Status}
	}
	if filter.RoleID != 0 {
		q.Conds = append(q.Conds, sharedrepo.Cond{Query: "id IN (SELECT sys_user_id FROM sys_user_role WHERE sys_role_id = ?)", Args: []any{filter.RoleID}})
	}
	return s.userRepo.PageList(ctx, page, pageSize, q)
}

func (s *UserService) GetProfile(ctx context.Context, id uint) (*model.SysUser, error) {
	user, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return nil, notFoundOr(err, "用户不存在")
	}
	return user, nil
}

type UpdateProfileRequest struct {
	Revision int64   `json:"revision" binding:"min=1"`
	Nickname *string `json:"nickname" binding:"omitempty,max=64"`
	Avatar   *string `json:"avatar" binding:"omitempty,max=255"`
}

func (s *UserService) UpdateProfile(ctx context.Context, op Operator, req *UpdateProfileRequest) error {
	if req.Nickname == nil && req.Avatar == nil {
		return errors.New("请选择要修改的个人资料")
	}
	return s.Update(ctx, op, op.UserID, &UpdateUserRequest{
		Revision: req.Revision, Nickname: req.Nickname, Avatar: req.Avatar,
	})
}

type ChangePasswordRequest struct {
	Revision    int64  `json:"revision" binding:"min=1"`
	OldPassword string `json:"old_password" binding:"required,max=128"`
	NewPassword string `json:"new_password" binding:"required,min=6,max=72"`
}

func (s *UserService) ChangePassword(ctx context.Context, op Operator, req *ChangePasswordRequest) error {
	user, err := s.GetProfile(ctx, op.UserID)
	if err != nil {
		return err
	}
	if !password.Check(req.OldPassword, user.Password) {
		return errors.New("当前密码不正确")
	}
	if req.OldPassword == req.NewPassword {
		return errors.New("新密码不能与当前密码相同")
	}
	return s.updateUser(ctx, op, user, &UpdateUserRequest{
		Revision: req.Revision, Password: req.NewPassword,
	})
}
