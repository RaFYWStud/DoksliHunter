// Package main menjadi titik masuk aplikasi server API dan worker pool Doksli Hunter.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"doksli-hunter/config"
	dbcfg "doksli-hunter/config/database"
	"doksli-hunter/config/middleware"
	"doksli-hunter/controller"
	"doksli-hunter/database/migration"
	"doksli-hunter/database/seed"
	"doksli-hunter/repository"
	"doksli-hunter/service"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg := config.Load()
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	gormDB, sqlDB, err := dbcfg.Init(cfg)
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	defer sqlDB.Close()

	if cfg.DBAutoMigrate {
		if err := migration.Run(gormDB); err != nil {
			log.Fatalf("migration failed: %v", err)
		}
	}
	if cfg.DBSeed {
		if err := seed.Run(gormDB); err != nil {
			log.Fatalf("seed failed: %v", err)
		}
	}

	var redisClient *redis.Client
	if cfg.RedisEnabled {
		redisClient = redis.NewClient(&redis.Options{
			Addr:     cfg.RedisAddr,
			Password: cfg.RedisPassword,
			DB:       cfg.RedisDB,
		})
		defer redisClient.Close()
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
	jobQueue := service.NewJobQueue(cfg, redisClient)
	searchSvc := service.NewSearchService(
		cfg, gormDB, jobRepo, candRepo, cacheRepo,
		storageSvc, mediaProc, discoveryEng, verifyEng, jobQueue,
	)
	feedbackSvc := service.NewFeedbackService(jobRepo, fbRepo, authRepo)

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go storageSvc.StartCleanupWorker(rootCtx)
	jobQueue.Start(rootCtx, searchSvc.ProcessQueuedJob)

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery(), middleware.CORS(cfg.CORSAllowOrigins), middleware.OptionalAuth(cfg))
	router.MaxMultipartMemory = max(cfg.MaxImageBytes, cfg.MaxVideoBytes)

	rateLimiter := middleware.NewRateLimiter(cfg.RateLimitRPM, time.Minute, redisClient)
	controller.RegisterRoutes(router, cfg, rateLimiter, searchSvc, feedbackSvc)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		log.Printf("Doksli Hunter API listening on :%s (db=%s, redis=%v)", cfg.Port, cfg.DBDriver, jobQueue.IsRedisConnected())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-rootCtx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
