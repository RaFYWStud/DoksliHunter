import type {
  CropRect,
  FeedbackLabel,
  HealthStatus,
  ProgressEvent,
  SearchResponse,
  StyleHint,
  SystemStats,
} from '../types/api';

const API_BASE = (import.meta.env.VITE_API_BASE_URL as string | undefined) || '/api/v1';

async function parseResponse<T>(res: Response): Promise<T> {
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const message = (data as { message?: string }).message || `Permintaan gagal (${res.status})`;
    throw new Error(message);
  }
  return data as T;
}

export async function submitSearch(
  file: File,
  crop: CropRect | null,
  enableFlipFallback: boolean,
  styleHint: StyleHint,
): Promise<SearchResponse> {
  const form = new FormData();
  form.append('file', file);
  if (crop && crop.w > 0 && crop.h > 0) {
    form.append('crop_x', String(Math.round(crop.x)));
    form.append('crop_y', String(Math.round(crop.y)));
    form.append('crop_w', String(Math.round(crop.w)));
    form.append('crop_h', String(Math.round(crop.h)));
  }
  form.append('enable_flip_fallback', String(enableFlipFallback));
  form.append('style_hint', styleHint);

  const res = await fetch(`${API_BASE}/search`, {
    method: 'POST',
    body: form,
  });
  return parseResponse<SearchResponse>(res);
}

export async function getSearchStatus(jobId: string): Promise<SearchResponse> {
  const res = await fetch(`${API_BASE}/search/${encodeURIComponent(jobId)}`);
  return parseResponse<SearchResponse>(res);
}

export function subscribeSearchEvents(
  jobId: string,
  onProgress: (event: ProgressEvent) => void,
  onError: () => void,
): () => void {
  const source = new EventSource(`${API_BASE}/search/${encodeURIComponent(jobId)}/events`);

  source.addEventListener('progress', (ev) => {
    try {
      const parsed = JSON.parse((ev as MessageEvent<string>).data) as ProgressEvent;
      onProgress(parsed);
    } catch {
      onError();
    }
  });

  source.onerror = () => {
    source.close();
    onError();
  };

  return () => {
    source.close();
  };
}

export async function submitFeedback(
  jobId: string,
  candidateUrl: string,
  label: FeedbackLabel,
): Promise<void> {
  const res = await fetch(`${API_BASE}/feedback`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      job_id: jobId,
      candidate_url: candidateUrl,
      label,
    }),
  });
  await parseResponse<{ status: string }>(res);
}

export async function getStats(): Promise<SystemStats> {
  const res = await fetch(`${API_BASE}/stats`);
  return parseResponse<SystemStats>(res);
}

export async function getHealth(): Promise<HealthStatus> {
  const res = await fetch(`${API_BASE}/health`);
  return parseResponse<HealthStatus>(res);
}
