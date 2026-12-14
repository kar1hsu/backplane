package handler

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/response"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/setting"
	"go.uber.org/zap"
)

type OperationLogHandler struct {
	svc *service.OperationLogService
	log *zap.SugaredLogger
}

func NewOperationLogHandler(svc *service.OperationLogService, log *zap.SugaredLogger) *OperationLogHandler {
	return &OperationLogHandler{svc: svc, log: log}
}

func logFilter(c *gin.Context, kind model.LogKind) *service.ListOperationLogRequest {
	req := &service.ListOperationLogRequest{
		Kind: kind, Username: c.Query("username"), Module: c.Query("module"),
		ClientIP: c.Query("client_ip"), Keyword: c.Query("keyword"),
		StartTime: c.Query("start_time"), EndTime: c.Query("end_time"),
	}
	if kind == model.LogOperation {
		req.ConfigKey = c.Query("config_key")
	}
	if s := c.Query("success"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			response.Fail(c, errcode.ErrParam, "请选择有效的日志结果")
			return nil
		}
		req.Success = &b
	}
	return req
}

func (h *OperationLogHandler) List(kind model.LogKind) gin.HandlerFunc {
	return func(c *gin.Context) {
		filter := logFilter(c, kind)
		if filter == nil {
			return
		}
		p := GetPagination(c)
		list, total, err := h.svc.List(c.Request.Context(), p.Page, p.PageSize, filter)
		if errors.Is(err, service.ErrLogTimeRange) {
			response.Fail(c, errcode.ErrParam, err.Error())
			return
		}
		if err != nil {
			h.log.Errorw("list logs", "err", err)
			response.Fail(c, errcode.ErrServer, "查询日志失败")
			return
		}
		response.OK(c, gin.H{"list": list, "total": total, "page": p.Page, "size": p.PageSize, "timezone": time.Local.String()})
	}
}

func (h *OperationLogHandler) GetByID(kind model.LogKind) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			response.Fail(c, errcode.ErrParam, "参数错误")
			return
		}
		entry, err := h.svc.GetByID(c.Request.Context(), kind, uint(id))
		if err != nil {
			failLookup(h.log, c, err, errcode.ErrNotFound, "日志不存在")
			return
		}
		response.OK(c, entry)
	}
}

func (h *OperationLogHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, errcode.ErrParam, "参数错误")
		return
	}
	if err := h.svc.Delete(c.Request.Context(), uint(id)); err != nil {
		failLookup(h.log, c, err, errcode.ErrNotFound, "日志不存在")
		return
	}
	response.OK(c, nil)
}

func (h *OperationLogHandler) Clear(c *gin.Context) {
	if err := h.svc.Clear(c.Request.Context()); err != nil {
		response.Fail(c, errcode.ErrServer, "清空操作日志失败")
		return
	}
	response.OK(c, nil)
}

func (h *OperationLogHandler) RetentionPreview(c *gin.Context) {
	var days *int
	if raw, ok := c.GetQuery("days"); ok {
		n, err := setting.ParseOperationLogRetainDays("int", raw)
		if err != nil {
			response.Fail(c, errcode.ErrParam, err.Error())
			return
		}
		days = &n
	}
	preview, err := h.svc.Preview(c.Request.Context(), days)
	if errors.Is(err, setting.ErrOperationLogRetainDays) {
		response.Fail(c, errcode.ErrParam, err.Error())
		return
	}
	if err != nil {
		h.log.Errorw("preview log retention", "err", err)
		response.Fail(c, errcode.ErrServer, "预览日志清理范围失败")
		return
	}
	response.OK(c, preview)
}

// CSV quoting alone does not prevent a spreadsheet from evaluating a cell.
func csvCell(value string) string {
	s := strings.TrimLeftFunc(value, unicode.IsSpace)
	if s != "" && strings.ContainsAny(s[:1], "=+-@") {
		return "'" + value
	}
	return value
}

func logColumns(kind model.LogKind) []string {
	if kind == model.LogLogin {
		return []string{"时间", "账号", "事件", "结果", "IP", "设备", "失败原因", "链路 ID"}
	}
	return []string{"时间", "操作人", "模块", "操作", "请求方法", "路径", "结果", "IP", "耗时（毫秒）", "失败原因", "链路 ID"}
}

func logRow(kind model.LogKind, e *model.SysOperationLog) []string {
	result := "失败"
	if e.Success {
		result = "成功"
	}
	fields := []string{e.CreatedAt.Local().Format("2006-01-02 15:04:05 -07:00"), e.Username}
	if kind == model.LogLogin {
		fields = append(fields, e.Action, result, e.ClientIP, e.UserAgent)
	} else {
		fields = append(fields, e.Module, e.Action, e.Method, e.Path, result, e.ClientIP, strconv.FormatInt(e.LatencyMs, 10))
	}
	fields = append(fields, e.ErrorMsg, e.TraceID)
	for i, v := range fields {
		fields[i] = csvCell(v)
	}
	return fields
}

func (h *OperationLogHandler) writeCSV(ctx context.Context, dst io.Writer, filter *service.ListOperationLogRequest) error {
	if _, err := io.WriteString(dst, "\uFEFF"); err != nil {
		return err
	}
	writer := csv.NewWriter(dst)
	writer.UseCRLF = true
	if err := writer.Write(logColumns(filter.Kind)); err != nil {
		return err
	}
	err := h.svc.Export(ctx, filter, func(entry *model.SysOperationLog) error {
		return writer.Write(logRow(filter.Kind, entry))
	})
	if err != nil {
		return err
	}
	writer.Flush()
	return writer.Error()
}

// CSV generation finishes before any headers are sent. Leave time for the
// download (or a JSON error) inside the client's three-minute timeout.
const (
	exportQueryTimeout = 150 * time.Second
	exportWriteTimeout = 175 * time.Second
)

func (h *OperationLogHandler) Export(kind model.LogKind) gin.HandlerFunc {
	return func(c *gin.Context) {
		filter := logFilter(c, kind)
		if filter == nil {
			return
		}
		// Finish the query before committing download headers. Spool to disk so
		// an interrupted scan can return JSON without buffering all rows in RAM.
		fail := func(err error) {
			if errors.Is(err, service.ErrLogTimeRange) {
				response.Fail(c, errcode.ErrParam, err.Error())
				return
			}
			h.log.Errorw("export logs", "kind", kind, "err", err)
			response.Fail(c, errcode.ErrServer, "导出日志失败")
		}
		deadline := time.Now().Add(exportWriteTimeout)
		if err := http.NewResponseController(c.Writer).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
			fail(err)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), exportQueryTimeout)
		defer cancel()
		file, err := os.CreateTemp("", "backplane-logs-*.csv")
		if err != nil {
			fail(err)
			return
		}
		defer func() {
			_ = file.Close()
			_ = os.Remove(file.Name())
		}()
		if err := h.writeCSV(ctx, file, filter); err != nil {
			fail(err)
			return
		}
		size, err := file.Seek(0, io.SeekCurrent)
		if err != nil {
			fail(err)
			return
		}
		filename := string(kind) + "-logs-" + time.Now().Format("20060102-150405") + ".csv"
		c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
		c.Header("Cache-Control", "no-store")
		c.DataFromReader(http.StatusOK, size, "text/csv; charset=utf-8", io.NewSectionReader(file, 0, size), nil)
	}
}
