package service

import (
	"context"
	"testing"
	"time"

	"doksli-hunter/config"
	"doksli-hunter/contract"
	"doksli-hunter/database/model"
)

func TestVerificationDeduplicationAndPurityScoring(t *testing.T) {
	cfg := config.Load()
	cfg.VisionLLMAPIKey = ""

	engine := NewVerificationEngine(cfg, nil, nil)
	job := &model.SearchJob{JobID: "req_test01"}
	pre := &contract.PreprocessOutput{Width: 800, Height: 600}

	raw := []contract.RawCandidate{
		{
			SourceURL:       "https://9gag.com/gag/repost1",
			Domain:          "9gag.com",
			EstimatedDate:   "2024-03-01",
			Width:           700,
			Height:          700,
			PHash:           "1111222233334444",
			OCRTextDetected: true,
			OCRTextCount:    4,
			ContextScore:    0.70,
			EngineSource:    "local_fallback",
		},
		{
			SourceURL:       "https://reuters.com/article/photo-early",
			Domain:          "reuters.com",
			EstimatedDate:   "2020-06-15",
			Width:           1920,
			Height:          1080,
			PHash:           "aaaa1111bbbb2222",
			OCRTextDetected: false,
			ContextScore:    0.95,
			EngineSource:    "local_fallback",
		},
		{
			SourceURL:       "https://mirror-blog.example/copy",
			Domain:          "mirror-blog.example",
			EstimatedDate:   "2022-01-10",
			Width:           1280,
			Height:          720,
			PHash:           "aaaa1111bbbb2223",
			OCRTextDetected: false,
			ContextScore:    0.85,
			EngineSource:    "local_fallback",
		},
	}

	results, _, err := engine.VerifyAndScore(context.Background(), job, pre, raw)
	if err != nil {
		t.Fatalf("verify and score failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 deduplicated results, got %d", len(results))
	}
	if results[0].Domain != "reuters.com" {
		t.Fatalf("expected reuters.com ranked first, got %s", results[0].Domain)
	}
	if results[0].PurityScore <= results[1].PurityScore {
		t.Fatalf("expected clean primary source (%d) > meme repost (%d)", results[0].PurityScore, results[1].PurityScore)
	}
}

func TestCircuitBreakerTransitions(t *testing.T) {
	cb := NewCircuitBreaker(2, 50*time.Millisecond)
	if !cb.Allow() {
		t.Fatal("expected initial circuit closed")
	}

	cb.RecordFailure()
	if !cb.Allow() {
		t.Fatal("expected circuit still closed after 1 failure")
	}

	cb.RecordFailure()
	if cb.Allow() {
		t.Fatal("expected circuit open after reaching threshold")
	}

	time.Sleep(60 * time.Millisecond)
	if !cb.Allow() {
		t.Fatal("expected circuit half-open after cooldown")
	}

	cb.RecordSuccess()
	if !cb.Allow() {
		t.Fatal("expected circuit closed after success")
	}
}
