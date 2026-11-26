package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// UploadBodyLimit leaves space for multipart headers and form fields beyond the file.
func UploadBodyLimit(maxFileBytes int64) gin.HandlerFunc {
	const multipartOverheadBytes int64 = 1024 * 1024
	maxBodyBytes := maxFileBytes + multipartOverheadBytes
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
		c.Next()
	}
}
