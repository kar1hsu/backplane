package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/services/api/internal/response"
	"github.com/kar1hsu/backplane/services/api/internal/storage"
	"go.uber.org/zap"
)

type UploadHandler struct {
	uploader          *storage.Local
	getResourceDomain func(context.Context) string
	log               *zap.SugaredLogger
}

type UploadResult struct {
	*storage.UploadedFile
	ResourceDomain string `json:"resource_domain"`
}

func NewUploadHandler(uploader *storage.Local, getResourceDomain func(context.Context) string, log *zap.SugaredLogger) *UploadHandler {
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
		resourceDomain := strings.TrimRight(strings.TrimSpace(h.getResourceDomain(c.Request.Context())), "/")
		response.OK(c, &UploadResult{
			UploadedFile:   result,
			ResourceDomain: resourceDomain,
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
