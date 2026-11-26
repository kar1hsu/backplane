package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestRecovery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	core, entries := observer.New(zap.ErrorLevel)
	router := gin.New()
	router.Use(Recovery(zap.New(core).Sugar()))
	router.GET("/panic", func(*gin.Context) { panic("handler panic") })
	router.GET("/disconnect", func(*gin.Context) { panic(fmt.Errorf("write: %w", syscall.EPIPE)) })

	const secret = "private-cookie"
	request := httptest.NewRequest(http.MethodGet, "/panic", nil)
	request.Header.Set("Cookie", "session="+secret)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("panic returned status %d, want 500", recorder.Code)
	}
	logs := entries.TakeAll()
	if len(logs) != 1 {
		t.Fatalf("recovery logged %d entries, want 1", len(logs))
	}
	fields := logs[0].ContextMap()
	stack, _ := fields["stack"].(string)
	if fields["method"] != http.MethodGet || fields["path"] != "/panic" || fields["panic"] != "handler panic" || stack == "" ||
		strings.Contains(fmt.Sprint(fields), secret) {
		t.Fatalf("unexpected recovery fields: %v", fields)
	}

	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/disconnect", nil))
	if recorder.Code == http.StatusInternalServerError || entries.Len() != 0 {
		t.Fatalf("broken connection was treated as an application panic: status %d, logs %v", recorder.Code, entries.All())
	}
}
