import { useEffect, useRef, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  Database,
  FlipHorizontal2,
  Info,
  Search,
  Shield,
  Trash2,
} from 'lucide-react';
import {
  getHealth,
  getSearchStatus,
  getStats,
  submitFeedback,
  submitSearch,
  subscribeSearchEvents,
} from './api/client';
import { CropCanvas } from './components/CropCanvas';
import { MediaDropzone } from './components/MediaDropzone';
import { ProgressTracker } from './components/ProgressTracker';
import { ResultCard } from './components/ResultCard';
import type {
  CropRect,
  FeedbackLabel,
  HealthStatus,
  SearchResponse,
  StyleHint,
  SystemStats,
} from './types/api';

export function App() {
  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [previewUrl, setPreviewUrl] = useState<string | null>(null);
  const [crop, setCrop] = useState<CropRect | null>(null);
  const [flipFallback, setFlipFallback] = useState(true);
  const [styleHint, setStyleHint] = useState<StyleHint>('auto');

  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [searchResult, setSearchResult] = useState<SearchResponse | null>(null);
  const [progressMsg, setProgressMsg] = useState('');
  const [elapsedMs, setElapsedMs] = useState(0);
  const [feedbackMap, setFeedbackMap] = useState<Record<string, FeedbackLabel>>({});

  const [stats, setStats] = useState<SystemStats | null>(null);
  const [health, setHealth] = useState<HealthStatus | null>(null);

  const cleanupSubRef = useRef<(() => void) | null>(null);
  const pollTimerRef = useRef<number | null>(null);

  const refreshSystemTelemetry = () => {
    getStats().then(setStats).catch(() => undefined);
    getHealth().then(setHealth).catch(() => undefined);
  };

  useEffect(() => {
    refreshSystemTelemetry();
    return () => {
      cleanupSubRef.current?.();
      if (pollTimerRef.current) window.clearInterval(pollTimerRef.current);
    };
  }, []);

  useEffect(() => {
    if (!selectedFile) {
      setPreviewUrl(null);
      return;
    }
    const url = URL.createObjectURL(selectedFile);
    setPreviewUrl(url);
    return () => URL.revokeObjectURL(url);
  }, [selectedFile]);

  const stopLiveListeners = () => {
    cleanupSubRef.current?.();
    cleanupSubRef.current = null;
    if (pollTimerRef.current) {
      window.clearInterval(pollTimerRef.current);
      pollTimerRef.current = null;
    }
  };

  const startTrackingJob = (jobId: string, startTime: number) => {
    stopLiveListeners();

    const startPolling = () => {
      if (pollTimerRef.current) return;
      pollTimerRef.current = window.setInterval(async () => {
        try {
          const latest = await getSearchStatus(jobId);
          setSearchResult(latest);
          setElapsedMs(performance.now() - startTime);
          if (latest.status === 'completed' || latest.status === 'failed') {
            stopLiveListeners();
            refreshSystemTelemetry();
          }
        } catch {
          stopLiveListeners();
        }
      }, 900);
    };

    cleanupSubRef.current = subscribeSearchEvents(
      jobId,
      async (evt) => {
        setProgressMsg(evt.message);
        setElapsedMs(performance.now() - startTime);
        setSearchResult((prev) =>
          prev ? { ...prev, status: evt.status, progress_stage: evt.progress_stage } : prev,
        );
        if (evt.status === 'completed' || evt.status === 'failed') {
          stopLiveListeners();
          try {
            const finalData = await getSearchStatus(jobId);
            setSearchResult(finalData);
          } finally {
            refreshSystemTelemetry();
          }
        }
      },
      () => {
        startPolling();
      },
    );
  };

  const handleSearch = async () => {
    if (!selectedFile || submitting) return;
    stopLiveListeners();
    setSubmitting(true);
    setError(null);
    setFeedbackMap({});
    const startTime = performance.now();

    try {
      const resp = await submitSearch(selectedFile, crop, flipFallback, styleHint);
      setSearchResult(resp);
      setElapsedMs(performance.now() - startTime);

      if (resp.cache_hit || resp.status === 'completed') {
        setProgressMsg('Hasil ditemukan langsung dari Visual Cache PostgreSQL.');
        refreshSystemTelemetry();
      } else {
        setProgressMsg('Job dikirim ke worker pool untuk preprocessing dan discovery.');
        startTrackingJob(resp.job_id, startTime);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Terjadi kesalahan saat mencari doksli.');
    } finally {
      setSubmitting(false);
    }
  };

  const handleFeedback = async (candidateUrl: string, label: FeedbackLabel) => {
    if (!searchResult) return;
    await submitFeedback(searchResult.job_id, candidateUrl, label);
    setFeedbackMap((prev) => ({ ...prev, [candidateUrl]: label }));
    refreshSystemTelemetry();
  };

  const isVideo = Boolean(
    selectedFile &&
      (selectedFile.type.startsWith('video/') || /\.(mp4|mov|webm)$/i.test(selectedFile.name)),
  );

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="topbar__brand">
          <div className="brand-mark">
            <Shield size={22} />
          </div>
          <div>
            <h1>Doksli Hunter</h1>
            <p className="muted small">
              Hybrid Search API + Targeted Scraping untuk Pelacakan Sumber Asli Meme
            </p>
          </div>
        </div>

        <div className="telemetry-strip">
          {health && (
            <span className="pill" title="Status Backend & Worker">
              <Activity size={14} /> Worker: {health.active_workers} · DB: {health.database} ·{' '}
              {health.pgvector ? 'pgvector' : 'cosine-fallback'}
            </span>
          )}
          {stats && (
            <span className="pill" title="Visual Cache Hit Rate">
              <Database size={14} /> Cache Hit: {(stats.cache_hit_rate * 100).toFixed(0)}% (
              {stats.total_searches} cari)
            </span>
          )}
        </div>
      </header>

      <main className="main-grid">
        <section className="panel">
          <div className="panel__title">
            <h2>1. Unggah & Bersihkan Media Meme</h2>
            {selectedFile && (
              <button
                type="button"
                className="btn btn--ghost btn--sm"
                onClick={() => {
                  stopLiveListeners();
                  setSelectedFile(null);
                  setCrop(null);
                  setSearchResult(null);
                  setError(null);
                }}
              >
                <Trash2 size={14} /> Ganti File
              </button>
            )}
          </div>

          {!selectedFile || !previewUrl ? (
            <MediaDropzone
              disabled={submitting}
              onFileSelected={(file) => {
                setSelectedFile(file);
                setCrop(null);
                setSearchResult(null);
                setError(null);
              }}
            />
          ) : (
            <div className="editor-stack">
              <CropCanvas
                file={selectedFile}
                previewUrl={previewUrl}
                crop={crop}
                onCropChange={setCrop}
              />

              <div className="options-bar">
                <label className="checkbox-label">
                  <input
                    type="checkbox"
                    checked={flipFallback}
                    onChange={(e) => setFlipFallback(e.target.checked)}
                  />
                  <FlipHorizontal2 size={15} />
                  <span>Aktifkan fallback mirror (flip horizontal) bila kueri utama gagal</span>
                </label>

                <label className="select-label">
                  <span>Gaya Visual:</span>
                  <select
                    value={styleHint}
                    onChange={(e) => setStyleHint(e.target.value as StyleHint)}
                  >
                    <option value="auto">Deteksi Otomatis</option>
                    <option value="photo">Foto / Adegan Film</option>
                    <option value="illustration">Ilustrasi / Anime</option>
                  </select>
                </label>
              </div>

              <button
                type="button"
                className="btn btn--primary"
                disabled={submitting}
                onClick={handleSearch}
              >
                <Search size={18} />
                {submitting ? 'Mengirim ke Pipeline...' : 'Lacak Dokumen Asli (Doksli)'}
              </button>
            </div>
          )}

          {error && (
            <div role="alert" className="alert alert--error">
              <AlertTriangle size={16} /> {error}
            </div>
          )}
        </section>

        {searchResult && (
          <ProgressTracker
            jobId={searchResult.job_id}
            status={searchResult.status}
            message={searchResult.error_message || progressMsg}
            cacheHit={searchResult.cache_hit}
            elapsedMs={elapsedMs}
          />
        )}

        {searchResult?.status === 'completed' && (
          <section className="panel results-panel">
            <div className="panel__title">
              <div>
                <h2>2. Peringkat Kandidat Sumber Asli ({searchResult.results.length})</h2>
                <p className="muted small">
                  Diurutkan berdasarkan skor kemurnian (OCR 30%, Kronologi 25%, Resolusi 20%, Domain 15%, Konteks 10%)
                </p>
              </div>
            </div>

            <div className="notice-banner">
              <Info size={16} />
              <span>
                {searchResult.notice ||
                  'Pencarian hanya mencakup indeks web publik. Sumber dari akun privat, grup tertutup, atau video terhapus tidak dapat diakses.'}
              </span>
            </div>

            {searchResult.results.length === 0 ? (
              <div className="empty-state">
                <p>Belum ditemukan kandidat doksli yang cocok pada indeks publik.</p>
                <p className="muted small">
                  Coba potong area teks/stiker dengan Manual Crop Canvas atau aktifkan fallback mirror.
                </p>
              </div>
            ) : (
              <div className="results-list">
                {searchResult.results.map((candidate) => (
                  <ResultCard
                    key={`${candidate.rank}-${candidate.source_url}`}
                    candidate={candidate}
                    inputPreviewUrl={previewUrl}
                    isVideoInput={isVideo}
                    submittedLabel={feedbackMap[candidate.source_url]}
                    onFeedback={handleFeedback}
                  />
                ))}
              </div>
            )}
          </section>
        )}
      </main>
    </div>
  );
}

export default App;
