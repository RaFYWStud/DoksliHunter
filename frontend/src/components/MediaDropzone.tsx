import { useEffect, useRef, useState } from 'react';
import { ClipboardPaste, FileVideo, ImagePlus, UploadCloud } from 'lucide-react';

const MAX_IMAGE_BYTES = 10 * 1024 * 1024;
const MAX_VIDEO_BYTES = 25 * 1024 * 1024;

const ALLOWED_IMAGE_MIME = new Set(['image/jpeg', 'image/png', 'image/webp']);
const ALLOWED_VIDEO_MIME = new Set(['video/mp4', 'video/quicktime', 'video/webm']);
const ALLOWED_EXTENSIONS = /\.(jpe?g|png|webp|mp4|mov|webm)$/i;

interface MediaDropzoneProps {
  onFileSelected: (file: File) => void;
  disabled?: boolean;
}

export function validateMediaFile(file: File): string | null {
  const isImage = ALLOWED_IMAGE_MIME.has(file.type) || /\.(jpe?g|png|webp)$/i.test(file.name);
  const isVideo = ALLOWED_VIDEO_MIME.has(file.type) || /\.(mp4|mov|webm)$/i.test(file.name);

  if (!isImage && !isVideo && !ALLOWED_EXTENSIONS.test(file.name)) {
    return 'Format file harus JPG, PNG, WEBP, MP4, MOV, atau WEBM.';
  }
  if (isImage && file.size > MAX_IMAGE_BYTES) {
    return 'Ukuran gambar melebihi batas maksimal 10 MB.';
  }
  if (isVideo && file.size > MAX_VIDEO_BYTES) {
    return 'Ukuran video melebihi batas maksimal 25 MB.';
  }
  if (file.size === 0) {
    return 'File kosong dan tidak dapat diproses.';
  }
  return null;
}

export function MediaDropzone({ onFileSelected, disabled }: MediaDropzoneProps) {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [dragging, setDragging] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const handleFile = (file: File | undefined | null) => {
    if (!file || disabled) return;
    const validationErr = validateMediaFile(file);
    if (validationErr) {
      setErrorMsg(validationErr);
      return;
    }
    setErrorMsg(null);
    onFileSelected(file);
  };

  useEffect(() => {
    const handlePaste = (e: ClipboardEvent) => {
      if (disabled) return;
      const items = e.clipboardData?.items;
      if (!items) return;
      for (const item of items) {
        if (item.kind === 'file') {
          const pasted = item.getAsFile();
          if (pasted) {
            e.preventDefault();
            handleFile(pasted);
            return;
          }
        }
      }
    };
    window.addEventListener('paste', handlePaste);
    return () => window.removeEventListener('paste', handlePaste);
  });

  return (
    <div className="dropzone-wrapper">
      <div
        role="button"
        tabIndex={0}
        aria-label="Unggah file meme melalui klik, seret, atau tempel clipboard"
        className={`dropzone ${dragging ? 'dropzone--active' : ''} ${disabled ? 'dropzone--disabled' : ''}`}
        onClick={() => !disabled && inputRef.current?.click()}
        onKeyDown={(e) => {
          if (!disabled && (e.key === 'Enter' || e.key === ' ')) {
            e.preventDefault();
            inputRef.current?.click();
          }
        }}
        onDragOver={(e) => {
          e.preventDefault();
          if (!disabled) setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragging(false);
          handleFile(e.dataTransfer.files?.[0]);
        }}
      >
        <input
          ref={inputRef}
          type="file"
          hidden
          accept=".jpg,.jpeg,.png,.webp,.mp4,.mov,.webm,image/jpeg,image/png,image/webp,video/mp4,video/quicktime,video/webm"
          onChange={(e) => {
            handleFile(e.target.files?.[0]);
            e.target.value = '';
          }}
        />
        <div className="dropzone__icon">
          <UploadCloud size={34} />
        </div>
        <h3>Seret meme ke sini, pilih file, atau tekan Ctrl+V</h3>
        <p className="muted">
          Mendukung gambar (JPG, PNG, WEBP hingga 10 MB) dan klip video pendek (MP4, MOV, WEBM hingga 25 MB)
        </p>
        <div className="dropzone__chips">
          <span className="chip">
            <ImagePlus size={14} /> Foto & Screenshot
          </span>
          <span className="chip">
            <FileVideo size={14} /> Video Pendek
          </span>
          <span className="chip">
            <ClipboardPaste size={14} /> Tempel Clipboard
          </span>
        </div>
      </div>

      {errorMsg && (
        <div role="alert" className="alert alert--error">
          {errorMsg}
        </div>
      )}
    </div>
  );
}
