package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/casbin/casbin/v2"
	casbinmodel "github.com/casbin/casbin/v2/model"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/glebarez/sqlite"
	admincache "github.com/kar1hsu/backplane/apps/admin/internal/cache"
	"github.com/kar1hsu/backplane/apps/admin/internal/jwt"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const rolePolicyTestModel = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && keyMatch2(r.obj, p.obj) && r.act == p.act || r.sub == "admin"
`

var superAdmin = Operator{UserID: 1, RoleCodes: []string{model.SuperAdminRoleCode}}

func TestSetMenusSynchronizesCasbinPolicies(t *testing.T) {
	f := setupServiceFixture(t)

	role := model.SysRole{Name: "Editor", Code: "editor", Status: 1}
	if err := f.db.Create(&role).Error; err != nil {
		t.Fatalf("create role: %v", err)
	}
	readAPI := model.SysAPI{Path: "/admin/users/:id", Method: "GET", Group: "user"}
	writeAPI := model.SysAPI{Path: "/admin/configs", Method: "PUT", Group: "config"}
	if err := f.db.Create(&readAPI).Error; err != nil {
		t.Fatalf("create read API: %v", err)
	}
	if err := f.db.Create(&writeAPI).Error; err != nil {
		t.Fatalf("create write API: %v", err)
	}
	readMenu := model.SysMenu{Name: "用户查看", Type: 2, Status: 1, Visible: 1}
	writeMenu := model.SysMenu{Name: "配置保存", Type: 2, Status: 1, Visible: 1}
	if err := f.db.Create(&readMenu).Error; err != nil {
		t.Fatalf("create read menu: %v", err)
	}
	if err := f.db.Create(&writeMenu).Error; err != nil {
		t.Fatalf("create write menu: %v", err)
	}
	if err := f.db.Model(&readMenu).Association("APIs").Replace(&readAPI); err != nil {
		t.Fatalf("associate read API: %v", err)
	}
	if err := f.db.Model(&writeMenu).Association("APIs").Replace(&writeAPI); err != nil {
		t.Fatalf("associate write API: %v", err)
	}

	service := f.roles
	if err := setCurrentMenus(t, service, superAdmin, role.ID, []uint{readMenu.ID}); err != nil {
		t.Fatalf("SetMenus(read) error = %v", err)
	}
	assertEnforced(t, f.enforcer, "editor", "/admin/users/42", "GET", true)
	assertEnforced(t, f.enforcer, "editor", "/admin/configs", "PUT", false)

	if err := setCurrentMenus(t, service, superAdmin, role.ID, []uint{writeMenu.ID}); err != nil {
		t.Fatalf("SetMenus(write) error = %v", err)
	}
	assertEnforced(t, f.enforcer, "editor", "/admin/users/42", "GET", false)
	assertEnforced(t, f.enforcer, "editor", "/admin/configs", "PUT", true)

	var associatedMenus []model.SysMenu
	if err := f.db.Model(&role).Association("Menus").Find(&associatedMenus); err != nil {
		t.Fatalf("load role menus: %v", err)
	}
	if len(associatedMenus) != 1 || associatedMenus[0].ID != writeMenu.ID {
		t.Fatalf("associated menus = %+v", associatedMenus)
	}

	// Policies must persist in the same transaction as the menu assignment. A fresh
	// enforcer loading from the same DB sees exactly the latest rules.
	reloaded := newGormEnforcer(t, f.db)
	assertEnforced(t, reloaded, "editor", "/admin/configs", "PUT", true)
	assertEnforced(t, reloaded, "editor", "/admin/users/42", "GET", false)
}

// A database error after removal of the old rules must preserve the menu
// assignment, stored grants and the enforcer used by live requests.
func TestPolicyWriteFailureRollsBackMenusAndDirectGrants(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := context.Background()
	role := model.SysRole{Name: "Editor", Code: "editor"}
	old := model.SysMenu{Name: "Old", APIs: []model.SysAPI{{Path: "/old", Method: "GET"}}}
	next := model.SysMenu{Name: "Next", APIs: []model.SysAPI{{Path: "/next", Method: "GET"}}}
	f.mustCreate(t, &role)
	f.mustCreate(t, &old)
	f.mustCreate(t, &next)
	if err := setCurrentMenus(t, f.roles, superAdmin, role.ID, []uint{old.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec(`CREATE TRIGGER reject_rule BEFORE INSERT ON casbin_rule
		BEGIN SELECT RAISE(ABORT, 'injected rule write failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	if err := setCurrentMenus(t, f.roles, superAdmin, role.ID, []uint{next.ID}); err == nil {
		t.Fatal("menu assignment succeeded after rule write failed")
	}
	if err := f.roles.SetAPIs(ctx, superAdmin, role.ID, []RoleAPIItem{{Path: "/next", Method: "GET"}}); err == nil {
		t.Fatal("direct grant succeeded after rule write failed")
	}
	menus, err := f.roles.roleRepo.GetMenusByRoleID(ctx, role.ID)
	if err != nil || len(menus) != 1 || menus[0].ID != old.ID {
		t.Fatalf("menu assignment after rollback = %+v, %v", menus, err)
	}
	for _, e := range []*casbin.SyncedEnforcer{f.enforcer, newGormEnforcer(t, f.db)} {
		assertEnforced(t, e, role.Code, "/old", "GET", true)
		assertEnforced(t, e, role.Code, "/next", "GET", false)
	}
}

// Seed menus share APIs (用户详情 and 编辑用户 both grant GET /admin/users/:id).
// Assigning both must not trip casbin_rule's unique index and wipe the role.
func TestSetMenusWithSharedAPIs(t *testing.T) {
	f := setupServiceFixture(t)

	role := model.SysRole{Name: "Editor", Code: "editor", Status: 1}
	if err := f.db.Create(&role).Error; err != nil {
		t.Fatalf("create role: %v", err)
	}
	detailAPI := model.SysAPI{Path: "/admin/users/:id", Method: "GET", Group: "user"}
	editAPI := model.SysAPI{Path: "/admin/users/:id", Method: "PUT", Group: "user"}
	if err := f.db.Create(&detailAPI).Error; err != nil {
		t.Fatalf("create detail API: %v", err)
	}
	if err := f.db.Create(&editAPI).Error; err != nil {
		t.Fatalf("create edit API: %v", err)
	}
	detailMenu := model.SysMenu{Name: "用户详情", Type: 2, Status: 1, Visible: 1, APIs: []model.SysAPI{detailAPI}}
	editMenu := model.SysMenu{Name: "编辑用户", Type: 2, Status: 1, Visible: 1, APIs: []model.SysAPI{detailAPI, editAPI}}
	if err := f.db.Create(&detailMenu).Error; err != nil {
		t.Fatalf("create detail menu: %v", err)
	}
	if err := f.db.Create(&editMenu).Error; err != nil {
		t.Fatalf("create edit menu: %v", err)
	}

	service := f.roles
	if err := setCurrentMenus(t, service, superAdmin, role.ID, []uint{detailMenu.ID}); err != nil {
		t.Fatalf("SetMenus(detail) error = %v", err)
	}
	if err := setCurrentMenus(t, service, superAdmin, role.ID, []uint{detailMenu.ID, editMenu.ID}); err != nil {
		t.Fatalf("SetMenus(detail, edit) error = %v", err)
	}

	assertEnforced(t, f.enforcer, "editor", "/admin/users/42", "GET", true)
	assertEnforced(t, f.enforcer, "editor", "/admin/users/42", "PUT", true)
	if got := f.countStoredRules(t, "editor"); got != 2 {
		t.Fatalf("stored rules = %d, want 2", got)
	}
}

func TestSetAPIsDeduplicatesRules(t *testing.T) {
	f := setupServiceFixture(t)

	role := model.SysRole{Name: "Editor", Code: "editor", Status: 1}
	if err := f.db.Create(&role).Error; err != nil {
		t.Fatalf("create role: %v", err)
	}

	err := f.roles.SetAPIs(context.Background(), superAdmin, role.ID, []RoleAPIItem{
		{Path: "/admin/users", Method: "GET"},
		{Path: "/admin/users", Method: "GET"},
		{Path: "/admin/users/:id", Method: "DELETE"},
	})
	if err != nil {
		t.Fatalf("SetAPIs() error = %v", err)
	}

	assertEnforced(t, f.enforcer, "editor", "/admin/users", "GET", true)
	assertEnforced(t, f.enforcer, "editor", "/admin/users/42", "DELETE", true)
	if got := f.countStoredRules(t, "editor"); got != 2 {
		t.Fatalf("stored rules = %d, want 2", got)
	}
}

type serviceFixture struct {
	db       *gorm.DB
	enforcer *casbin.SyncedEnforcer
	roles    *RoleService
	menus    *MenuService
	apis     *APIService
	users    *UserService
	configs  *ConfigService
	auth     *AuthService
}

func setupServiceFixture(t *testing.T) *serviceFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	if err := db.AutoMigrate(&model.SysUser{}, &model.SysRole{}, &model.SysMenu{}, &model.SysAPI{}, &model.SysConfig{}, &model.SysDictionary{}, &model.SysDictionaryItem{}); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })

	server := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	store := cache.NewRedisStore(redisClient, "service-test:")
	sessions := admincache.New(store)
	settingCache := setting.NewCache(store)
	settings := setting.NewReader(db, settingCache)

	// Use the production adapter for its unique index and auto-save behavior.
	enforcer := newGormEnforcer(t, db)
	users := repository.NewUserRepo(db)
	roles := repository.NewRoleRepo(db)
	menus := repository.NewMenuRepo(db)
	apis := repository.NewApiRepo(db)
	policies := NewPolicyService(roles, menus, enforcer, sessions)
	tokens := jwt.New(jwt.Config{Secret: strings.Repeat("s", 32), Expire: 60, Issuer: "backplane-test"})
	return &serviceFixture{
		db: db, enforcer: enforcer,
		roles:   NewRoleService(roles, menus, policies),
		menus:   NewMenuService(menus, roles, apis, users, policies),
		apis:    NewAPIService(apis, menus, policies),
		users:   NewUserService(users, roles, settings, sessions),
		configs: NewConfigService(repository.NewConfigRepo(db), settingCache),
		auth:    NewAuthService(users, settings, sessions, tokens, zap.NewNop().Sugar()),
	}
}

func newGormEnforcer(t *testing.T, db *gorm.DB) *casbin.SyncedEnforcer {
	t.Helper()

	modelConfig, err := casbinmodel.NewModelFromString(rolePolicyTestModel)
	if err != nil {
		t.Fatalf("NewModelFromString() error = %v", err)
	}
	adapter, err := gormadapter.NewAdapterByDB(db)
	if err != nil {
		t.Fatalf("NewAdapterByDB() error = %v", err)
	}
	enforcer, err := casbin.NewSyncedEnforcer(modelConfig, adapter)
	if err != nil {
		t.Fatalf("NewSyncedEnforcer() error = %v", err)
	}
	return enforcer
}

func (f *serviceFixture) countStoredRules(t *testing.T, roleCode string) int64 {
	t.Helper()

	var count int64
	if err := f.db.Table("casbin_rule").Where("ptype = ? AND v0 = ?", "p", roleCode).Count(&count).Error; err != nil {
		t.Fatalf("count casbin rules: %v", err)
	}
	return count
}

func assertEnforced(t *testing.T, enforcer *casbin.SyncedEnforcer, role, path, method string, want bool) {
	t.Helper()

	got, err := enforcer.Enforce(role, path, method)
	if err != nil {
		t.Fatalf("Enforce(%q, %q, %q) error = %v", role, path, method, err)
	}
	if got != want {
		t.Fatalf("Enforce(%q, %q, %q) = %v, want %v", role, path, method, got, want)
	}
}

// Requests call Enforce while admins rewrite policies; run with -race to catch
// unsynchronized access to the enforcer's policy maps.
func TestEnforceConcurrentWithPolicyUpdates(t *testing.T) {
	f := setupServiceFixture(t)

	role := model.SysRole{Name: "Editor", Code: "editor", Status: 1}
	if err := f.db.Create(&role).Error; err != nil {
		t.Fatalf("create role: %v", err)
	}
	service := f.roles

	done := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
					_, _ = f.enforcer.Enforce("editor", "/admin/users/42", "GET")
				}
			}
		}()
	}

	for i := 0; i < 20; i++ {
		err := service.SetAPIs(context.Background(), superAdmin, role.ID, []RoleAPIItem{
			{Path: "/admin/users/:id", Method: "GET"},
			{Path: fmt.Sprintf("/admin/items/%d", i), Method: "PUT"},
		})
		if err != nil {
			close(done)
			wg.Wait()
			t.Fatalf("SetAPIs() error = %v", err)
		}
	}
	close(done)
	wg.Wait()
}

// Existing grant tests always submit the version of the menus they just read.
func setCurrentMenus(t *testing.T, svc *RoleService, op Operator, roleID uint, ids []uint) error {
	t.Helper()
	role, err := svc.GetByID(t.Context(), roleID)
	if err != nil {
		t.Fatal(err)
	}
	return svc.SetMenus(t.Context(), op, roleID, SetRoleMenusRequest{MenuIDs: ids, MenuVersion: role.MenuVersion})
}

func TestRoleMenuVersionRejectsStaleAssignment(t *testing.T) {
	f := setupPrivilegeFixture(t)
	ctx, id := t.Context(), f.editorRole.ID
	other := model.SysMenu{Name: "C", Type: 1, Status: 1}
	f.mustCreate(t, &other)
	api := model.SysAPI{Path: "/reports", Method: "GET"}
	f.mustCreate(t, &api)
	if err := f.db.Model(&f.menuB).Association("APIs").Replace(&api); err != nil {
		t.Fatal(err)
	}
	first, err := f.roles.GetByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.roles.Preview(ctx, superAdmin, id)
	if err != nil || second.MenuVersion == "" || second.MenuVersion != first.MenuVersion {
		t.Fatalf("inconsistent role snapshot: %+v, %v", second, err)
	}
	assign := func(version string, ids ...uint) error {
		return f.roles.SetMenus(ctx, superAdmin, id, SetRoleMenusRequest{MenuIDs: ids, MenuVersion: version})
	}
	if err := assign(first.MenuVersion, f.menuB.ID, f.menuA.ID); err != nil {
		t.Fatal(err)
	}
	if err := assign(second.MenuVersion, f.menuA.ID, other.ID); !errors.Is(err, ErrRoleMenusChanged) {
		t.Fatalf("stale assignment: %v", err)
	}
	latest, err := f.roles.Preview(ctx, superAdmin, id)
	if err != nil || latest.MenuVersion == first.MenuVersion || len(latest.Menus) != 2 {
		t.Fatalf("latest menus: %+v, %v", latest, err)
	}
	assertEnforced(t, f.enforcer, f.editorRole.Code, api.Path, api.Method, true)
	if err := assign(latest.MenuVersion, f.menuA.ID, f.menuB.ID); err != nil {
		t.Fatal(err)
	}
	if err := assign(latest.MenuVersion, []uint{}...); err != nil {
		t.Fatalf("clearing after reordering the same set: %v", err)
	}
	assertEnforced(t, f.enforcer, f.editorRole.Code, api.Path, api.Method, false)
}

func TestConcurrentMenuAssignmentsCommitOnce(t *testing.T) {
	f := setupPrivilegeFixture(t)
	ctx, id := t.Context(), f.auditorRole.ID
	original, err := f.roles.GetByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, menu := range []uint{f.menuA.ID, f.menuB.ID} {
		go func() {
			<-start
			results <- f.roles.SetMenus(ctx, superAdmin, id, SetRoleMenusRequest{
				MenuVersion: original.MenuVersion, MenuIDs: []uint{menu},
			})
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a != nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, ErrRoleMenusChanged) {
		t.Fatalf("want one success and one conflict, got %v, %v", a, b)
	}
}
