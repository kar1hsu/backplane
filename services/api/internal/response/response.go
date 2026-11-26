package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/response"
)

const (
	ErrServer = 10000
	ErrParam  = 10001
)

func OK(c *gin.Context, data any) {
	response.JSON(c, http.StatusOK, 0, "success", data)
}

func Fail(c *gin.Context, code int, message string) {
	response.JSON(c, http.StatusOK, code, message, nil)
}

func NotFound(c *gin.Context) {
	response.JSON(c, http.StatusNotFound, http.StatusNotFound, "接口不存在", nil)
	c.Abort()
}
