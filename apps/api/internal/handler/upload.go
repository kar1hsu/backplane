package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/api/internal/response"
	"github.com/kar1hsu/backplane/apps/api/internal/storage"
	"go.uber.org/zap"
)

type UploadHandler struct {
	uploader          storage.Store
	getResourceDomain func(context.Context) string
	log               *zap.SugaredLogger
}

type UploadResult struct {
	*storage.UploadedFile
	ResourceDomain string `json:"resource_domain"`
	FullURL        string `json:"full_url"`
}

func NewUploadHandler(uploader storage.Store, getResourceDomain func(context.Context) string, log *zap.SugaredLogger) *UploadHandler {
	return &UploadHandler{
		uploader:          uploader,
		getResourceDomain: getResourceDomain,
		log:               log,
	}
}

func (h *UploadHandler) Upload(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			response.Fail(c, response.ErrParam, "文件大小超过限制")
			return
		}
		response.Fail(c, response.ErrParam, "请选择上传文件")
		return
	}

	if h.uploader == nil {
		response.Fail(c, response.ErrServer, "文件存储服务未初始化")
		return
	}

	result, err := h.uploader.Save(file, c.PostForm("folder"))
	switch {
	case err == nil:
		scheme := "http"
		if c.Request.TLS != nil {
			scheme = "https"
		}
		resourceDomain, fullURL := storage.ResolveURL(result.URL, h.getResourceDomain(c.Request.Context()), scheme+"://"+c.Request.Host)
		response.OK(c, &UploadResult{
			UploadedFile:   result,
			ResourceDomain: resourceDomain,
			FullURL:        fullURL,
		})
	case errors.Is(err, storage.ErrEmptyFile):
		response.Fail(c, response.ErrParam, "上传文件不能为空")
	case errors.Is(err, storage.ErrFileTooLarge):
		response.Fail(c, response.ErrParam, "文件大小超过限制")
	case errors.Is(err, storage.ErrInvalidFileType):
		response.Fail(c, response.ErrParam, "不支持的文件类型")
	case errors.Is(err, storage.ErrInvalidFolder):
		response.Fail(c, response.ErrParam, "文件夹名称不合法")
	default:
		h.log.Errorw("upload file failed", "err", err)
		response.Fail(c, response.ErrServer, "文件上传失败")
	}
}

func LocalFile(files *storage.Local) gin.HandlerFunc {
	return func(c *gin.Context) {
		name := strings.TrimPrefix(c.Param("file"), "/")
		file, contentType, err := files.Open(name)
		if err != nil {
			response.NotFound(c)
			return
		}
		defer func() { _ = file.Close() }()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			response.NotFound(c)
			return
		}
		c.Header("Content-Type", contentType)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
		http.ServeContent(c.Writer, c.Request, name, info.ModTime(), file)
	}
}
