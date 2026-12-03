package controller_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"doksli-hunter/config"
	dbcfg "doksli-hunter/config/database"
	"doksli-hunter/config/middleware"
	"doksli-hunter/contract"
	"doksli-hunter/controller"
	"doksli-hunter/database/migration"
	"doksli-hunter/database/seed"
	"doksli-hunter/repository"
	"doksli-hunter/service"

	"github.com/gin-gonic/gin"
)

func setupTestRouter(t *testing.T) (*gin.Engine, func()) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	tmpDir := t.TempDir()
	cfg := config.Load()
	cfg.DBDriver = "sqlite"
	cfg.DBSQLitePath = filepath.Join(tmpDir, "test.db")
	cfg.TempDir = filepath.Join(tmpDir, "uploads")
	cfg.RedisEnabled = false
	cfg.RateLimitRPM = 50
	cfg.SerpAPIKey = ""
	cfg.YandexSearchAPIKey = ""
	cfg.TinEyeAPIKey = ""
	cfg.SauceNAOAPIKey = ""
	cfg.VisionLLMAPIKey = ""

	gormDB, sqlDB, err := dbcfg.Init(cfg)
	if err != nil {
		t.Fatalf("db init: %v", err)
	}
	if err := migration.Run(gormDB); err != nil {
		t.Fatalf("migration: %v", err)
	}
	if err := seed.Run(gormDB); err != nil {
		t.Fatalf("seed: %v", err)
	}

	jobRepo := repository.NewSearchJobRepository(gormDB)
	candRepo := repository.NewCandidateRepository(gormDB)
	cacheRepo := repository.NewVisualCacheRepository(gormDB)
	authRepo := repository.NewDomainAuthorityRepository(gormDB)
	fbRepo := repository.NewFeedbackRepository(gormDB)
	metricsRepo := repository.NewMetricsRepository(gormDB)

	storageSvc := service.NewStorageService(cfg, jobRepo)
	mediaProc := service.NewMediaProcessor(cfg)
	discoveryEng := service.NewDiscoveryEngine(cfg, metricsRepo)
	verifyEng := service.NewVerificationEngine(cfg, authRepo, metricsRepo)
	jobQueue := service.NewJobQueue(cfg, nil)
	searchSvc := service.NewSearchService(
		cfg, gormDB, jobRepo, candRepo, cacheRepo,
		storageSvc, mediaProc, discoveryEng, verifyEng, jobQueue,
	)
	feedbackSvc := service.NewFeedbackService(jobRepo, fbRepo, authRepo)

	ctx, cancel := context.WithCancel(context.Background())
	jobQueue.Start(ctx, searchSvc.ProcessQueuedJob)

	router := gin.New()
	router.Use(middleware.CORS([]string{"*"}))
	limiter := middleware.NewRateLimiter(cfg.RateLimitRPM, time.Minute, nil)
	controller.RegisterRoutes(router, cfg, limiter, searchSvc, feedbackSvc)

	cleanup := func() {
		cancel()
		_ = sqlDB.Close()
	}
	return router, cleanup
}

func makeSamplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 2), G: uint8(y * 2), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func postMultipartImage(t *testing.T, router *gin.Engine, filename string, payload []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = part.Write(payload)
	_ = writer.WriteField("crop_x", "4")
	_ = writer.WriteField("crop_y", "4")
	_ = writer.WriteField("crop_w", "88")
	_ = writer.WriteField("crop_h", "88")
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/search", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestEndToEndSearchCacheHitAndFeedback(t *testing.T) {
	router, cleanup := setupTestRouter(t)
	defer cleanup()

	badRec := postMultipartImage(t, router, "bad.txt", []byte("not-a-valid-media-file-payload"))
	if badRec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 for invalid mime, got %d", badRec.Code)
	}

	pngBytes := makeSamplePNG(t)
	rec := postMultipartImage(t, router, "meme.png", pngBytes)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 accepted, got %d (%s)", rec.Code, rec.Body.String())
	}

	var submitResp contract.SearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &submitResp); err != nil {
		t.Fatalf("unmarshal submit resp: %v", err)
	}
	if submitResp.JobID == "" {
		t.Fatal("expected non-empty job_id")
	}

	var finalResp contract.SearchResponse
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		statusReq := httptest.NewRequest(http.MethodGet, "/api/v1/search/"+submitResp.JobID, nil)
		statusRec := httptest.NewRecorder()
		router.ServeHTTP(statusRec, statusReq)
		if statusRec.Code != http.StatusOK {
			t.Fatalf("unexpected status code: %d", statusRec.Code)
		}
		_ = json.Unmarshal(statusRec.Body.Bytes(), &finalResp)
		if finalResp.Status == "completed" {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if finalResp.Status != "completed" || len(finalResp.Results) == 0 {
		t.Fatalf("expected completed search with results, got status=%s len=%d", finalResp.Status, len(finalResp.Results))
	}
	if finalResp.Results[0].Domain == "9gag.com" {
		t.Fatalf("expected 9gag.com penalized below primary sources")
	}

	cacheRec := postMultipartImage(t, router, "meme-again.png", pngBytes)
	if cacheRec.Code != http.StatusOK {
		t.Fatalf("expected 200 instant cache hit on second search, got %d (%s)", cacheRec.Code, cacheRec.Body.String())
	}
	var cacheResp contract.SearchResponse
	_ = json.Unmarshal(cacheRec.Body.Bytes(), &cacheResp)
	if !cacheResp.CacheHit || len(cacheResp.Results) == 0 {
		t.Fatalf("expected cache_hit=true with cached results")
	}

	fbBody, _ := json.Marshal(contract.FeedbackInput{
		JobID:        submitResp.JobID,
		CandidateURL: finalResp.Results[0].SourceURL,
		Label:        "is_doksli",
		Notes:        "Sumber berita asli",
	})
	fbReq := httptest.NewRequest(http.MethodPost, "/api/v1/feedback", bytes.NewReader(fbBody))
	fbReq.Header.Set("Content-Type", "application/json")
	fbRec := httptest.NewRecorder()
	router.ServeHTTP(fbRec, fbReq)
	if fbRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 created for feedback, got %d (%s)", fbRec.Code, fbRec.Body.String())
	}

	statsReq := httptest.NewRequest(http.MethodGet, "/api/v1/stats", nil)
	statsRec := httptest.NewRecorder()
	router.ServeHTTP(statsRec, statsReq)
	if statsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 stats, got %d", statsRec.Code)
	}
}
