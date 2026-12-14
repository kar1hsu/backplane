package handler

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/middleware"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestAuditFiltersExportAndPreview(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&model.SysOperationLog{}, &model.SysConfig{}); err != nil {
		t.Fatal(err)
	}
	handler := NewOperationLogHandler(service.NewOperationLogService(sharedrepo.NewOperationLogRepo(db), setting.NewReader(db, nil)), zap.NewNop().Sugar())
	router := gin.New()
	router.GET("/logs", handler.List(model.LogOperation))
	router.GET("/export", handler.Export(model.LogOperation))
	router.GET("/preview", handler.RetentionPreview)
	router.GET("/login", handler.List(model.LogLogin))
	router.GET("/login/export", handler.Export(model.LogLogin))
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
	read := func(path string, code int, dest any) {
		t.Helper()
		w := get(path)
		var envelope struct {
			Code int
			Data json.RawMessage
		}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || w.Code != 200 || envelope.Code != code {
			t.Fatalf("%s: %s, %v", path, w.Body.String(), err)
		}
		if dest != nil {
			if err := json.Unmarshal(envelope.Data, dest); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i, field := range []string{"site.long_name · 备注", "site.longxname", "site.long_name"} {
		entry := model.SysOperationLog{
			Username: "editor", ClientIP: "127.0.0.1", Module: "settings", Action: "编辑,配置",
			Route: "/admin/configs/:id", Path: "/admin/configs/1", Success: true,
			ReqParams: "do-not-export", RespParams: "do-not-export",
			Changes: []model.AuditChange{{Field: field, Before: "do-not-export", After: "updated"}},
		}
		if i == 2 {
			entry.Kind = model.LogLogin
			entry.UserAgent = "browser"
		}
		entry.CreatedAt = time.Now().AddDate(0, 0, -10)
		if err := db.Create(&entry).Error; err != nil {
			t.Fatal(err)
		}
	}
	const filter = "?username=editor&client_ip=127.0.0.1&module=settings&keyword=updated&config_key=site.long_name&success=true"
	var page struct {
		Total    int
		List     []model.SysOperationLog
		Timezone string
	}
	read("/logs"+filter, 0, &page)
	if page.Total != 1 || len(page.List) != 1 || page.List[0].ID != 1 {
		t.Fatalf("bad filter: %+v", page)
	}
	read("/login?keyword=browser", 0, &page)
	if page.Total != 1 || page.List[0].Kind != model.LogLogin {
		t.Fatalf("login filter: %+v", page)
	}
	read("/export?success=oops", errcode.ErrParam, nil)
	for _, path := range []string{"/logs", "/login", "/export", "/login/export"} {
		for _, query := range []string{
			"start_time=2026-02-30", "end_time=oops", "start_time=2026-02-01&end_time=2026-01-31",
			"end_time=2026-06-01T16:00:00%2B24:00", "start_time=2026-06-01T16:00:00%2B08:60",
			"start_time=2026-06-01T08:00:00.001Z&end_time=2026-06-01T16:00:00.000%2B08:00",
		} {
			read(path+"?"+query, errcode.ErrParam, nil)
		}
	}
	if page.Timezone != time.Local.String() {
		t.Fatalf("list timezone=%q, want %q", page.Timezone, time.Local)
	}
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	for path, want := range map[string]int{"/export" + filter: 2, "/export?username=nobody": 1} {
		w := get(path)
		body := w.Body.String()
		rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\uFEFF"))).ReadAll()
		if err != nil || w.Header().Get("Content-Length") != strconv.Itoa(len(body)) ||
			!strings.HasPrefix(body, "\uFEFF") || strings.Contains(body, "do-not-export") ||
			len(rows) != want || (want == 2 && rows[1][3] != "编辑,配置") || !strings.Contains(w.Header().Get("Content-Disposition"), ".csv") {
			t.Fatalf("export %s: %q, %v", path, body, err)
		}
	}
	// SQLite allows non-numeric values in integer columns. The second row
	// scanned (descending ID) fails after a valid row has already been read.
	if err := db.Exec("UPDATE sys_operation_log SET latency_ms = 'invalid' WHERE id = 1").Error; err != nil {
		t.Fatal(err)
	}
	read("/export", errcode.ErrServer, nil)
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatalf("temporary export files left behind: %v, %v", files, err)
	}
	if err := db.Create(&model.SysConfig{Key: setting.OperationLogRetainDaysKey, Type: "int", Value: "7", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	for path, days := range map[string]int{"/preview": 7, "/preview?days=20": 20, "/preview?days=0": 0} {
		var p service.RetentionPreview
		read(path, 0, &p)
		if p.Days != days || p.Enabled != (days != 0) || (p.Cutoff == nil) != (days == 0) || (days == 7 && p.Count != 2) || (days != 7 && p.Count != 0) {
			t.Fatalf("preview %s: %+v", path, p)
		}
	}
	read("/preview?days=3651", errcode.ErrParam, nil)
}

func TestSlowExportExtendsWriteDeadlineThroughAudit(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&model.SysOperationLog{}, &model.SysAPI{}); err != nil {
		t.Fatal(err)
	}
	log := zap.NewNop().Sugar()
	repo := sharedrepo.NewOperationLogRepo(db)
	h := NewOperationLogHandler(service.NewOperationLogService(repo, nil), log)
	r := gin.New()
	r.Use(middleware.NewAuditLog(repo, log).OperationLog(repository.NewApiRepo(db)))
	const path = "/admin/operation-logs/export/csv"
	r.GET(path, h.Export(model.LogOperation))

	// The production server normally permits 60 seconds. Scale down both
	// delays to exercise a slower query without a minute-long unit test.
	const normalLimit = 100 * time.Millisecond
	const queryDelay = 200 * time.Millisecond
	if err := db.Callback().Row().Before("gorm:row").Register("test:slow_export", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Context.Deadline(); !ok {
			t.Error("unbounded export query")
		}
		time.Sleep(queryDelay)
	}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(r)
	srv.Config.WriteTimeout = normalLimit
	srv.Start()
	defer srv.Close()
	res, err := srv.Client().Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/csv") || !strings.HasPrefix(string(body), "\uFEFF") {
		t.Fatalf("slow CSV: status=%d, body=%q, err=%v", res.StatusCode, body, err)
	}
}

func TestCSVUsesSystemTimezoneWithOffset(t *testing.T) {
	entry := &model.SysOperationLog{}
	entry.CreatedAt = time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)
	want := entry.CreatedAt.Local().Format("2006-01-02 15:04:05 -07:00")
	for _, kind := range []model.LogKind{model.LogLogin, model.LogOperation} {
		if got := logRow(kind, entry)[0]; got != want {
			t.Fatalf("%s time = %q, want %q", kind, got, want)
		}
	}
}

func TestCSVCell(t *testing.T) {
	for _, v := range []string{"=1+1", " +2", "\t-3", "@sample"} {
		if csvCell(v) != "'"+v {
			t.Errorf("unescaped cell %q", v)
		}
	}
	if csvCell("普通文本") != "普通文本" {
		t.Error("unexpected plain text formatting")
	}
}
