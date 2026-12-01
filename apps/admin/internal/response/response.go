package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/response"
)

func OK(c *gin.Context, data any) {
	response.JSON(c, http.StatusOK, 0, "success", data)
}

func Fail(c *gin.Context, code int, message string) {
	response.JSON(c, http.StatusOK, code, message, nil)
}

func Unauthorized(c *gin.Context, message string) {
	response.JSON(c, http.StatusUnauthorized, http.StatusUnauthorized, message, nil)
	c.Abort()
}

func Forbidden(c *gin.Context, message string) {
	response.JSON(c, http.StatusForbidden, http.StatusForbidden, message, nil)
	c.Abort()
}

func NotFound(c *gin.Context, message string) {
	response.JSON(c, http.StatusNotFound, http.StatusNotFound, message, nil)
	c.Abort()
}

func Unavailable(c *gin.Context, message string) {
	response.JSON(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, message, nil)
	c.Abort()
}
