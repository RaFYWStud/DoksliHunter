import { CheckCircle2, Clock, Loader2, Sparkles, XCircle } from 'lucide-react';
import type { JobStatus } from '../types/api';

interface ProgressTrackerProps {
  jobId: string;
  status: JobStatus;
  message: string;
  cacheHit: boolean;
  elapsedMs: number;
}

const STAGES: { key: JobStatus; label: string; desc: string }[] = [
  { key: 'queued', label: 'Antrean', desc: 'Validasi magic bytes & job queue' },
  { key: 'preprocessing', label: 'Preprocessing', desc: 'Trim border, OCR, keyframe & pHash' },
  { key: 'discovering', label: 'Pencarian Paralel', desc: 'Google Lens, Yandex, TinEye & scraper' },
  { key: 'verifying', label: 'Verifikasi & Skor', desc: 'Ekstrak metadata, dedup & Vision LLM' },
  { key: 'completed', label: 'Selesai', desc: 'Kandidat doksli siap ditinjau' },
];

function stageRank(status: JobStatus): number {
  const idx = STAGES.findIndex((s) => s.key === status);
  return idx === -1 ? 0 : idx;
}

export function ProgressTracker({
  jobId,
  status,
  message,
  cacheHit,
  elapsedMs,
}: ProgressTrackerProps) {
  const currentRank = stageRank(status);

  return (
    <section className="panel progress-panel" aria-live="polite">
      <div className="progress-panel__header">
        <div>
          <span className="eyebrow">Job ID: {jobId}</span>
          <h2>Status Pipeline Pencarian</h2>
        </div>
        <div className="progress-panel__badges">
          {cacheHit && (
            <span className="badge badge--cache">
              <Sparkles size={14} /> Visual Cache Hit (&lt;1s)
            </span>
          )}
          <span className="badge badge--time">
            <Clock size={14} /> {(elapsedMs / 1000).toFixed(2)}s
          </span>
        </div>
      </div>

      <ol className="stepper">
        {STAGES.map((stage, idx) => {
          const isDone = status === 'completed' || idx < currentRank;
          const isActive = status !== 'completed' && status !== 'failed' && idx === currentRank;
          const isFailed = status === 'failed' && idx === currentRank;

          return (
            <li
              key={stage.key}
              className={`stepper__item ${isDone ? 'is-done' : ''} ${isActive ? 'is-active' : ''} ${isFailed ? 'is-failed' : ''}`}
            >
              <div className="stepper__icon">
                {isFailed ? (
                  <XCircle size={18} />
                ) : isDone ? (
                  <CheckCircle2 size={18} />
                ) : isActive ? (
                  <Loader2 size={18} className="spin" />
                ) : (
                  <span>{idx + 1}</span>
                )}
              </div>
              <div className="stepper__body">
                <strong>{stage.label}</strong>
                <span>{stage.desc}</span>
              </div>
            </li>
          );
        })}
      </ol>

      {message && <p className="progress-panel__message">{message}</p>}
    </section>
  );
}
