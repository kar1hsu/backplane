package middleware

import (
	"fmt"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	sharedmiddleware "github.com/kar1hsu/backplane/internal/middleware"
)

func CORS(origins []string) (gin.HandlerFunc, error) {
	policy := cors.Config{
		AllowAllOrigins: len(origins) == 0,
		AllowOrigins:    origins,
		AllowMethods:    []string{"GET", "HEAD", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},
		AllowHeaders:    []string{"Origin", "Content-Type", "Authorization", "Accept", "Range"},
		ExposeHeaders:   []string{"Content-Length", "Content-Range", "Accept-Ranges"},
		MaxAge:          12 * time.Hour,
	}
	if err := policy.Validate(); err != nil {
		return nil, fmt.Errorf("api.cors.allow_origins: %w", err)
	}
	if err := sharedmiddleware.ValidateCORSOriginPatterns(origins); err != nil {
		return nil, fmt.Errorf("api.cors.allow_origins: %w", err)
	}
	return cors.New(policy), nil
}
