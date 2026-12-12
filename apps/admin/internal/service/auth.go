package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/kar1hsu/backplane/apps/admin/internal/cache"
	jwtpkg "github.com/kar1hsu/backplane/apps/admin/internal/jwt"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/password"
	"github.com/kar1hsu/backplane/internal/setting"
	"gorm.io/gorm"
)

// Fallbacks for the security.login_* settings when unset or invalid.
const (
	defaultLoginFailLimit   = 5
	defaultLoginLockMinutes = 15
)

type AuthService struct {
	userRepo          *repository.UserRepo
	settings          *setting.Reader
	cache             *cache.Cache
	tokens            *jwtpkg.Tokens
	log               *zap.SugaredLogger
	dummyPasswordHash func() string
}

func NewAuthService(userRepo *repository.UserRepo, settings *setting.Reader, cache *cache.Cache, tokens *jwtpkg.Tokens, log *zap.SugaredLogger) *AuthService {
	return &AuthService{
		userRepo: userRepo,
		settings: settings,
		cache:    cache,
		tokens:   tokens,
		log:      log,
		// Compare against a real bcrypt hash even if no account matches.
		dummyPasswordHash: sync.OnceValue(func() string {
			secret := make([]byte, 32)
			_, _ = rand.Read(secret)
			hash, _ := password.Hash(fmt.Sprintf("%x", secret))
			return hash
		}),
	}
}

type LoginRequest struct {
	Username string `json:"username" binding:"required,max=64"`
	Password string `json:"password" binding:"required,max=128"`
}

type LoginResponse struct {
	Token    string `json:"token"`
	UserID   uint   `json:"user_id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
}

// Login verifies credentials under a per (username, IP) attempt limit.
//
// Unknown usernames and wrong passwords get the same message and the same
// bcrypt cost, and the disabled-account check runs only after the password
// matches, so responses do not reveal which usernames exist.
func (s *AuthService) Login(ctx context.Context, req *LoginRequest, ip string) (*LoginResponse, error) {
	limit, window := s.loginLimits(ctx)

	// Count the attempt before checking it (atomic INCR), so concurrent
	// requests cannot all pass a separate "is it locked?" read first.
	attempts, err := s.cache.IncrLoginFail(req.Username, ip, window)
	if err != nil {
		s.log.Warnw("login limiter unavailable", "err", err)
	}
	if attempts > limit {
		minutes := int(s.cache.GetLoginLockTTL(req.Username, ip).Minutes()) + 1
		return nil, fmt.Errorf("登录失败次数过多，请 %d 分钟后重试", minutes)
	}

	user, err := s.userRepo.GetByUsername(ctx, req.Username)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		s.cache.DecrLoginFail(req.Username, ip) // a DB failure is not a wrong guess
		s.log.Errorw("login: load user failed", "err", err)
		return nil, errors.New("登录服务暂时不可用，请稍后重试")
	}

	passwordHash := s.dummyPasswordHash()
	if user != nil {
		passwordHash = user.Password
	}
	if !password.Check(req.Password, passwordHash) || user == nil {
		if remaining := limit - attempts; remaining > 0 {
			return nil, fmt.Errorf("用户名或密码错误，还可尝试 %d 次", remaining)
		}
		return nil, errors.New("登录失败次数过多，账户已被临时锁定")
	}

	if user.Status != 1 {
		return nil, errors.New("用户已被禁用")
	}

	s.cache.ClearLoginFail(req.Username, ip)

	token, err := s.tokens.GenerateToken(user.ID, user.Username, user.TokenVersion)
	if err != nil {
		return nil, errors.New("生成 Token 失败")
	}

	if err := s.userRepo.RecordLogin(ctx, user.ID, ip); err != nil {
		s.log.Warnw("login: record last login failed", "user_id", user.ID, "err", err)
	}

	return &LoginResponse{
		Token:    token,
		UserID:   user.ID,
		Username: user.Username,
		Nickname: user.Nickname,
	}, nil
}

func (s *AuthService) Logout(ctx context.Context, token string) error {
	claims, err := s.tokens.ParseToken(token)
	if err != nil {
		return nil // 无效/已过期的 token 无需拉黑
	}
	ttl := time.Until(claims.ExpiresAt.Time)
	if ttl <= 0 {
		return nil
	}
	// 只按 token 的剩余寿命拉黑，避免黑名单条目长期占用 Redis
	return s.cache.BlacklistToken(token, ttl)
}

// loginLimits reads the lockout policy from the runtime settings.
func (s *AuthService) loginLimits(ctx context.Context) (int64, time.Duration) {
	limit := s.settings.GetInt(ctx, setting.LoginFailLimitKey)
	if limit <= 0 {
		limit = defaultLoginFailLimit
	}
	minutes := s.settings.GetInt(ctx, setting.LoginLockMinutesKey)
	if minutes <= 0 {
		minutes = defaultLoginLockMinutes
	}
	return int64(limit), time.Duration(minutes) * time.Minute
}
