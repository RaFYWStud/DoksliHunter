export type JobStatus =
  | 'queued'
  | 'preprocessing'
  | 'discovering'
  | 'verifying'
  | 'completed'
  | 'failed';

export type FeedbackLabel = 'is_doksli' | 'still_edited';

export type StyleHint = 'auto' | 'photo' | 'illustration';

export interface CropRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface CandidateResult {
  rank: number;
  source_url: string;
  domain: string;
  title?: string;
  thumbnail_url?: string;
  purity_score: number;
  estimated_date: string;
  resolution: string;
  ocr_text_detected: boolean;
  vision_verified?: boolean;
  engine_source?: string;
  reasons: string[];
}

export interface SearchResponse {
  job_id: string;
  status: JobStatus;
  progress_stage?: string;
  cache_hit: boolean;
  media_type: 'image' | 'video';
  similarity_score?: number;
  notice?: string;
  error_message?: string;
  results: CandidateResult[];
}

export interface ProgressEvent {
  job_id: string;
  status: JobStatus;
  progress_stage: string;
  message: string;
  cache_hit: boolean;
  timestamp: string;
}

export interface SystemStats {
  total_searches: number;
  cache_hits: number;
  cache_hit_rate: number;
  completed_jobs: number;
  failed_jobs: number;
  pipeline_success_rate: number;
  total_api_cost_usd: number;
  avg_cost_per_search_usd: number;
  feedback_count: number;
}

export interface HealthStatus {
  status: string;
  database: string;
  redis: string;
  pgvector: boolean;
  ffmpeg: boolean;
  tesseract: boolean;
  active_workers: number;
}
