package controller

import (
	"net/http"

	"doksli-hunter/config/pkg"
	"doksli-hunter/contract"

	"github.com/gin-gonic/gin"
)

type FeedbackController struct {
	feedbackSvc contract.FeedbackService
}

func NewFeedbackController(feedbackSvc contract.FeedbackService) *FeedbackController {
	return &FeedbackController{feedbackSvc: feedbackSvc}
}

func (fc *FeedbackController) SubmitFeedback(c *gin.Context) {
	var input contract.FeedbackInput
	if err := c.ShouldBindJSON(&input); err != nil {
		RespondError(c, pkg.ErrBadRequest("payload JSON umpan balik tidak valid", err))
		return
	}

	fb, err := fc.feedbackSvc.SubmitFeedback(c.Request.Context(), input)
	if err != nil {
		RespondError(c, err)
		return
	}
	RespondJSON(c, http.StatusCreated, gin.H{
		"status":   "recorded",
		"feedback": fb,
	})
}
