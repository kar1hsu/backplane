// Package response writes the JSON envelope used by Backplane's HTTP services.
package response

import "github.com/gin-gonic/gin"

type envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

func JSON(c *gin.Context, httpStatus, code int, message string, data any) {
	c.JSON(httpStatus, envelope{Code: code, Message: message, Data: data})
}
