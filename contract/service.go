package contract

import (
	"context"
	"time"

	"doksli-hunter/database/model"
)

type SearchSubmitInput struct {
	Filename           string
	Data               []byte
	CropX              int
	CropY              int
	CropW              int
	CropH              int
	EnableFlipFallback bool
	StyleHint          string
}

type SearchResponse struct {
	JobID           string                  `json:"job_id"`
	Status          string                  `json:"status"`
	ProgressStage   string                  `json:"progress_stage,omitempty"`
	CacheHit        bool                    `json:"cache_hit"`
	MediaType       string                  `json:"media_type"`
	SimilarityScore float64                 `json:"similarity_score,omitempty"`
	Notice          string                  `json:"notice,omitempty"`
	ErrorMessage    string                  `json:"error_message,omitempty"`
	Results         []model.CandidateResult `json:"results"`
}

type ProgressEvent struct {
	JobID         string    `json:"job_id"`
	Status        string    `json:"status"`
	ProgressStage string    `json:"progress_stage"`
	Message       string    `json:"message"`
	CacheHit      bool      `json:"cache_hit"`
	Timestamp     time.Time `json:"timestamp"`
}

type PreprocessInput struct {
	FilePath  string
	Data      []byte
	MediaType string
	MimeType  string
	CropX     int
	CropY     int
	CropW     int
	CropH     int
	StyleHint string
}

type PreprocessOutput struct {
	MediaType       string
	MimeType        string
	Width           int
	Height          int
	PHash           string
	DHash           string
	Embedding       []float32
	OCRTextDetected bool
	OCRTextSample   string
	BorderTrimmed   bool
	IsIllustration  bool
	CleanImageBytes []byte
	OCRCroppedBytes []byte
	FlippedBytes    []byte
	Keyframes       [][]byte
}

type DiscoveryInput struct {
	JobID              string
	MediaType          string
	StyleHint          string
	IsIllustration     bool
	EnableFlipFallback bool
	PrimaryImage       []byte
	OCRCroppedImage    []byte
	FlippedImage       []byte
	Keyframes          [][]byte
	OCRTextSample      string
}

type RawCandidate struct {
	SourceURL       string
	Domain          string
	Title           string
	ThumbnailURL    string
	MediaAssetURL   string
	EstimatedDate   string
	Width           int
	Height          int
	EngineSource    string
	ContextScore    float64
	PHash           string
	OCRTextDetected bool
	OCRTextCount    int
}

type DiscoveryOutput struct {
	Candidates    []RawCandidate
	TotalCostUSD  float64
	ProvidersUsed []string
}

type FeedbackInput struct {
	JobID        string `json:"job_id" binding:"required"`
	CandidateURL string `json:"candidate_url" binding:"required"`
	Label        string `json:"label" binding:"required"`
	Notes        string `json:"notes"`
}

type HealthStatus struct {
	Status        string `json:"status"`
	Database      string `json:"database"`
	Redis         string `json:"redis"`
	PGVector      bool   `json:"pgvector"`
	FFmpeg        bool   `json:"ffmpeg"`
	Tesseract     bool   `json:"tesseract"`
	ActiveWorkers int    `json:"active_workers"`
}

type StorageService interface {
	SaveTempFile(jobID, ext string, data []byte) (string, error)
	ReadFile(path string) ([]byte, error)
	DeleteFile(path string) error
	StartCleanupWorker(ctx context.Context)
}

type MediaProcessor interface {
	Preprocess(ctx context.Context, input PreprocessInput) (*PreprocessOutput, error)
	HasFFmpeg() bool
	HasTesseract() bool
}

type DiscoveryEngine interface {
	Discover(ctx context.Context, input DiscoveryInput) (*DiscoveryOutput, error)
}

type VerificationEngine interface {
	VerifyAndScore(ctx context.Context, job *model.SearchJob, pre *PreprocessOutput, raw []RawCandidate) ([]model.CandidateResult, float64, error)
}

type JobQueue interface {
	Enqueue(ctx context.Context, jobID string) error
	Start(ctx context.Context, handler func(context.Context, string) error)
	PublishProgress(event ProgressEvent)
	Subscribe(jobID string) (<-chan ProgressEvent, func())
	IsRedisConnected() bool
}

type SearchService interface {
	SubmitSearch(ctx context.Context, input SearchSubmitInput) (*SearchResponse, int, error)
	ProcessQueuedJob(ctx context.Context, jobID string) error
	GetJobStatus(ctx context.Context, jobID string) (*SearchResponse, error)
	SubscribeProgress(jobID string) (<-chan ProgressEvent, func())
	GetStats(ctx context.Context) (*SystemStats, error)
	Health(ctx context.Context) *HealthStatus
}

type FeedbackService interface {
	SubmitFeedback(ctx context.Context, input FeedbackInput) (*model.UserFeedback, error)
}
