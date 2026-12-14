package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
)

func TestConfigFailureCodes(t *testing.T) {
	for _, tt := range []struct {
		err  error
		code int
	}{
		{repository.ErrConfigChanged, http.StatusConflict},
		{fmt.Errorf("%s: %w", setting.OperationLogRetainDaysKey, setting.ErrOperationLogRetainDays), errcode.ErrParam},
	} {
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		configFailure(ctx, tt.err)
		var result struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code != tt.code || result.Message != tt.err.Error() {
			t.Fatalf("error %v returned %s, decode error %v", tt.err, w.Body.String(), err)
		}
	}
}

func TestConfigWritesRequireIdentityAndPositiveRevision(t *testing.T) {
	h := NewConfigHandler(nil)
	engine := gin.New()
	engine.PUT("/configs", h.BatchUpdate)
	engine.PUT("/configs/:id", h.Update)
	engine.DELETE("/configs/:id", h.Delete)

	for _, tt := range []struct {
		name, method, path, body string
	}{
		{"update without revision", http.MethodPut, "/configs/1", `{"name":"Test","value":"updated"}`},
		{"update with zero revision", http.MethodPut, "/configs/1", `{"name":"Test","revision":0}`},
		{"update with string revision", http.MethodPut, "/configs/1", `{"name":"Test","revision":"1"}`},
		{"batch without value", http.MethodPut, "/configs", `{"items":[{"id":1,"key":"valid","revision":1,"value":"new"},{"id":2,"key":"test","revision":1}]}`},
		{"batch with null value", http.MethodPut, "/configs", `{"items":[{"id":1,"key":"test","revision":1,"value":null}]}`},
		{"batch without id", http.MethodPut, "/configs", `{"items":[{"value":"","key":"missing","revision":1}]}`},
		{"batch with zero id", http.MethodPut, "/configs", `{"items":[{"value":"","id":0,"key":"invalid","revision":1}]}`},
		{"batch without key", http.MethodPut, "/configs", `{"items":[{"value":"","id":1,"revision":1}]}`},
		{"batch with a missing revision", http.MethodPut, "/configs", `{"items":[{"value":"","id":1,"key":"valid","revision":1},{"value":"","id":2,"key":"missing"}]}`},
		{"batch with a null revision", http.MethodPut, "/configs", `{"items":[{"value":"","id":1,"key":"invalid","revision":null}]}`},
		{"batch with a negative revision", http.MethodPut, "/configs", `{"items":[{"value":"","id":1,"key":"invalid","revision":-1}]}`},
		{"delete without revision", http.MethodDelete, "/configs/1", ""},
		{"delete with zero revision", http.MethodDelete, "/configs/1?revision=0", ""},
		{"delete with a negative revision", http.MethodDelete, "/configs/1?revision=-1", ""},
		{"delete with malformed revision", http.MethodDelete, "/configs/1?revision=abc", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			engine.ServeHTTP(w, req)
			var result struct {
				Code int `json:"code"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK || result.Code != errcode.ErrParam {
				t.Fatalf("HTTP %d, body %s, decode error %v", w.Code, w.Body.String(), err)
			}
		})
	}
}
