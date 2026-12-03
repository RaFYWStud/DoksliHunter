import { useState } from 'react';
import {
  Check,
  Columns2,
  ExternalLink,
  Flag,
  Image as ImageIcon,
  ShieldCheck,
  Sparkles,
  ThumbsUp,
} from 'lucide-react';
import type { CandidateResult, FeedbackLabel } from '../types/api';

interface ResultCardProps {
  candidate: CandidateResult;
  inputPreviewUrl: string | null;
  isVideoInput: boolean;
  submittedLabel?: FeedbackLabel;
  onFeedback: (candidateUrl: string, label: FeedbackLabel) => Promise<void>;
}

function scoreTone(score: number): string {
  if (score >= 80) return 'score--high';
  if (score >= 55) return 'score--mid';
  return 'score--low';
}

export function ResultCard({
  candidate,
  inputPreviewUrl,
  isVideoInput,
  submittedLabel,
  onFeedback,
}: ResultCardProps) {
  const [submitting, setSubmitting] = useState(false);
  const [compareOpen, setCompareOpen] = useState(false);
  const [imgBroken, setImgBroken] = useState(false);

  const sendFeedback = async (label: FeedbackLabel) => {
    if (submitting) return;
    setSubmitting(true);
    try {
      await onFeedback(candidate.source_url, label);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <article className="result-card">
      <div className="result-card__rank">#{candidate.rank}</div>

      <div className="result-card__thumb">
        {candidate.thumbnail_url && !imgBroken ? (
          <img
            src={candidate.thumbnail_url}
            alt={candidate.title || candidate.domain}
            loading="lazy"
            onError={() => setImgBroken(true)}
          />
        ) : (
          <div className="thumb-fallback">
            <ImageIcon size={28} />
            <span>{candidate.domain}</span>
          </div>
        )}
      </div>

      <div className="result-card__content">
        <div className="result-card__top">
          <div>
            <div className="result-card__meta-row">
              <span className="domain-pill">{candidate.domain}</span>
              {candidate.engine_source && (
                <span className="engine-pill">{candidate.engine_source}</span>
              )}
              {candidate.vision_verified && (
                <span className="vision-pill">
                  <Sparkles size={12} /> Vision Verified
                </span>
              )}
            </div>
            <h3>{candidate.title || candidate.source_url}</h3>
            <a
              href={candidate.source_url}
              target="_blank"
              rel="noopener noreferrer"
              className="source-link"
            >
              <span>{candidate.source_url}</span>
              <ExternalLink size={14} />
            </a>
          </div>

          <div className={`purity-badge ${scoreTone(candidate.purity_score)}`}>
            <span className="purity-badge__value">{candidate.purity_score}</span>
            <span className="purity-badge__label">Purity Score</span>
          </div>
        </div>

        <div className="result-card__specs">
          <span>Tanggal Rilis: <strong>{candidate.estimated_date || 'Tidak diketahui'}</strong></span>
          <span>Resolusi: <strong>{candidate.resolution || 'Tidak tersedia'}</strong></span>
          <span>
            Status Teks OCR:{' '}
            <strong className={candidate.ocr_text_detected ? 'text-warn' : 'text-ok'}>
              {candidate.ocr_text_detected ? 'Terdeteksi teks overlay' : 'Bersih tanpa teks'}
            </strong>
          </span>
        </div>

        <ul className="reasons-list">
          {candidate.reasons.map((reason, idx) => (
            <li key={idx}>
              <ShieldCheck size={14} /> {reason}
            </li>
          ))}
        </ul>

        <div className="result-card__actions">
          <div className="feedback-group">
            <button
              type="button"
              disabled={submitting || submittedLabel === 'is_doksli'}
              className={`btn btn--sm ${submittedLabel === 'is_doksli' ? 'btn--success' : 'btn--ghost'}`}
              onClick={() => sendFeedback('is_doksli')}
            >
              {submittedLabel === 'is_doksli' ? <Check size={14} /> : <ThumbsUp size={14} />}
              Ini Doksli
            </button>
            <button
              type="button"
              disabled={submitting || submittedLabel === 'still_edited'}
              className={`btn btn--sm ${submittedLabel === 'still_edited' ? 'btn--warn' : 'btn--ghost'}`}
              onClick={() => sendFeedback('still_edited')}
            >
              {submittedLabel === 'still_edited' ? <Check size={14} /> : <Flag size={14} />}
              Masih Editan
            </button>
          </div>

          {!isVideoInput && inputPreviewUrl && candidate.thumbnail_url && !imgBroken && (
            <button
              type="button"
              className="btn btn--sm btn--ghost"
              onClick={() => setCompareOpen((prev) => !prev)}
            >
              <Columns2 size={14} /> {compareOpen ? 'Tutup Perbandingan' : 'Bandingkan Visual'}
            </button>
          )}
        </div>

        {compareOpen && inputPreviewUrl && candidate.thumbnail_url && (
          <div className="compare-box">
            <div>
              <span className="muted small">Meme Input</span>
              <img src={inputPreviewUrl} alt="Meme input" />
            </div>
            <div>
              <span className="muted small">Kandidat ({candidate.domain})</span>
              <img src={candidate.thumbnail_url} alt="Kandidat doksli" />
            </div>
          </div>
        )}
      </div>
    </article>
  );
}
