package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"doksli-hunter/config"
	"doksli-hunter/config/pkg"

	"github.com/gin-gonic/gin"
)

const ContextSubjectKey = "auth_subject"

func OptionalAuth(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractBearer(c.GetHeader("Authorization"))
		if token != "" {
			if claims, err := pkg.VerifyToken(cfg.APITokenSecret, token); err == nil {
				c.Set(ContextSubjectKey, claims.Subject)
			}
		}
		c.Next()
	}
}

func RequireAdminAuth(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cfg.AdminAPIToken != "" {
			apiKey := c.GetHeader("X-API-Key")
			if subtle.ConstantTimeCompare([]byte(apiKey), []byte(cfg.AdminAPIToken)) == 1 {
				c.Set(ContextSubjectKey, "admin")
				c.Next()
				return
			}
		}

		token := extractBearer(c.GetHeader("Authorization"))
		if token == "" {
			err := pkg.ErrUnauthorized("autentikasi dibutuhkan")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Code, "message": err.Message})
			return
		}

		claims, err := pkg.VerifyToken(cfg.APITokenSecret, token)
		if err != nil {
			appErr := pkg.ErrUnauthorized("token tidak valid atau kedaluwarsa")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": appErr.Code, "message": appErr.Message})
			return
		}

		c.Set(ContextSubjectKey, claims.Subject)
		c.Next()
	}
}

func extractBearer(header string) string {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}
