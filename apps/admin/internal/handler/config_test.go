package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
)

func TestConfigWritesRequirePositiveRevision(t *testing.T) {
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
		{"batch with a missing revision", http.MethodPut, "/configs", `{"items":[{"key":"valid","revision":1},{"key":"missing"}]}`},
		{"batch with a null revision", http.MethodPut, "/configs", `{"items":[{"key":"invalid","revision":null}]}`},
		{"batch with a negative revision", http.MethodPut, "/configs", `{"items":[{"key":"invalid","revision":-1}]}`},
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
