package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"doksli-hunter/config"
	"doksli-hunter/config/pkg"
	"doksli-hunter/contract"

	"github.com/gin-gonic/gin"
)

type SearchController struct {
	cfg       *config.Config
	searchSvc contract.SearchService
}

func NewSearchController(cfg *config.Config, searchSvc contract.SearchService) *SearchController {
	return &SearchController{cfg: cfg, searchSvc: searchSvc}
}

func (sc *SearchController) SubmitSearch(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		RespondError(c, pkg.ErrBadRequest("field 'file' (multipart/form-data) wajib diisi", err))
		return
	}

	maxAllowed := max(sc.cfg.MaxImageBytes, sc.cfg.MaxVideoBytes)
	if fileHeader.Size > maxAllowed {
		RespondError(c, pkg.ErrPayloadTooLarge("ukuran file melebihi batas maksimal unggahan"))
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		RespondError(c, pkg.ErrBadRequest("gagal membuka file unggahan", err))
		return
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxAllowed+1))
	if err != nil {
		RespondError(c, pkg.ErrBadRequest("gagal membaca stream file", err))
		return
	}
	if int64(len(data)) > maxAllowed {
		RespondError(c, pkg.ErrPayloadTooLarge("ukuran file melebihi batas maksimal unggahan"))
		return
	}

	flipFallback := true
	if rawFlip := strings.TrimSpace(c.PostForm("enable_flip_fallback")); rawFlip != "" {
		if parsed, err := strconv.ParseBool(rawFlip); err == nil {
			flipFallback = parsed
		}
	}

	input := contract.SearchSubmitInput{
		Filename:           fileHeader.Filename,
		Data:               data,
		CropX:              parseIntField(c.PostForm("crop_x")),
		CropY:              parseIntField(c.PostForm("crop_y")),
		CropW:              parseIntField(c.PostForm("crop_w")),
		CropH:              parseIntField(c.PostForm("crop_h")),
		EnableFlipFallback: flipFallback,
		StyleHint:          strings.ToLower(strings.TrimSpace(c.PostForm("style_hint"))),
	}

	resp, statusCode, err := sc.searchSvc.SubmitSearch(c.Request.Context(), input)
	if err != nil {
		RespondError(c, err)
		return
	}
	RespondJSON(c, statusCode, resp)
}

func (sc *SearchController) GetSearchStatus(c *gin.Context) {
	jobID := strings.TrimSpace(c.Param("job_id"))
	if jobID == "" {
		RespondError(c, pkg.ErrBadRequest("job_id wajib diisi", nil))
		return
	}

	resp, err := sc.searchSvc.GetJobStatus(c.Request.Context(), jobID)
	if err != nil {
		RespondError(c, err)
		return
	}
	RespondJSON(c, http.StatusOK, resp)
}

func (sc *SearchController) StreamEvents(c *gin.Context) {
	jobID := strings.TrimSpace(c.Param("job_id"))
	if jobID == "" {
		RespondError(c, pkg.ErrBadRequest("job_id wajib diisi", nil))
		return
	}

	current, err := sc.searchSvc.GetJobStatus(c.Request.Context(), jobID)
	if err != nil {
		RespondError(c, err)
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	ch, unsubscribe := sc.searchSvc.SubscribeProgress(jobID)
	defer unsubscribe()

	initialPayload, _ := json.Marshal(contract.ProgressEvent{
		JobID:         current.JobID,
		Status:        current.Status,
		ProgressStage: current.ProgressStage,
		CacheHit:      current.CacheHit,
		Message:       "Terhubung ke pemantau progres",
		Timestamp:     time.Now().UTC(),
	})
	_, _ = c.Writer.WriteString("event: progress\ndata: " + string(initialPayload) + "\n\n")
	c.Writer.Flush()

	if current.Status == "completed" || current.Status == "failed" {
		return
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case evt, ok := <-ch:
			if !ok {
				return
			}
			b, _ := json.Marshal(evt)
			_, _ = c.Writer.WriteString("event: progress\ndata: " + string(b) + "\n\n")
			c.Writer.Flush()
			if evt.Status == "completed" || evt.Status == "failed" {
				return
			}
		case <-heartbeat.C:
			_, _ = c.Writer.WriteString(": keepalive\n\n")
			c.Writer.Flush()
		}
	}
}

func (sc *SearchController) Stats(c *gin.Context) {
	stats, err := sc.searchSvc.GetStats(c.Request.Context())
	if err != nil {
		RespondError(c, pkg.ErrInternal("gagal mengambil statistik sistem", err))
		return
	}
	RespondJSON(c, http.StatusOK, stats)
}

func (sc *SearchController) Health(c *gin.Context) {
	status := sc.searchSvc.Health(c.Request.Context())
	RespondJSON(c, http.StatusOK, status)
}

func parseIntField(raw string) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v < 0 {
		return 0
	}
	return v
}
