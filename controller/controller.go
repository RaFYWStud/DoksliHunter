// Package controller mendaftarkan endpoint REST/SSE HTTP dan helper respons JSON terstandar pada router Gin.
package controller

import (
	"net/http"

	"doksli-hunter/config"
	"doksli-hunter/config/middleware"
	"doksli-hunter/config/pkg"
	"doksli-hunter/contract"

	"github.com/gin-gonic/gin"
)

func RegisterRoutes(
	router *gin.Engine,
	cfg *config.Config,
	rateLimiter *middleware.RateLimiter,
	searchSvc contract.SearchService,
	feedbackSvc contract.FeedbackService,
) {
	searchCtrl := NewSearchController(cfg, searchSvc)
	feedbackCtrl := NewFeedbackController(feedbackSvc)

	v1 := router.Group("/api/v1")
	{
		v1.GET("/health", searchCtrl.Health)
		v1.GET("/stats", searchCtrl.Stats)
		v1.POST("/search", rateLimiter.Middleware(), searchCtrl.SubmitSearch)
		v1.GET("/search/:job_id", searchCtrl.GetSearchStatus)
		v1.GET("/search/:job_id/events", searchCtrl.StreamEvents)
		v1.POST("/feedback", feedbackCtrl.SubmitFeedback)
	}
}

func RespondError(c *gin.Context, err error) {
	if appErr, ok := pkg.AsAppError(err); ok {
		c.JSON(appErr.StatusCode, gin.H{
			"error":   appErr.Code,
			"message": appErr.Message,
		})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{
		"error":   "INTERNAL_ERROR",
		"message": err.Error(),
	})
}

func RespondJSON(c *gin.Context, status int, payload any) {
	c.JSON(status, payload)
}
