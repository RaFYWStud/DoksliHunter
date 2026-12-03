import { useEffect, useRef, useState } from 'react';
import { Crop, RotateCcw } from 'lucide-react';
import type { CropRect } from '../types/api';

interface CropCanvasProps {
  file: File;
  previewUrl: string;
  crop: CropRect | null;
  onCropChange: (crop: CropRect | null) => void;
}

interface DrawBox {
  startX: number;
  startY: number;
  endX: number;
  endY: number;
}

export function CropCanvas({ file, previewUrl, crop, onCropChange }: CropCanvasProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const imgRef = useRef<HTMLImageElement | null>(null);
  const [naturalSize, setNaturalSize] = useState({ w: 0, h: 0 });
  const [displayScale, setDisplayScale] = useState(1);
  const [drawing, setDrawing] = useState(false);
  const [box, setBox] = useState<DrawBox | null>(null);

  const isVideo = file.type.startsWith('video/') || /\.(mp4|mov|webm)$/i.test(file.name);

  useEffect(() => {
    if (isVideo) return;
    const img = new Image();
    img.onload = () => {
      imgRef.current = img;
      setNaturalSize({ w: img.naturalWidth, h: img.naturalHeight });
      setBox(null);
    };
    img.src = previewUrl;
  }, [previewUrl, isVideo]);

  useEffect(() => {
    if (isVideo) return;
    const canvas = canvasRef.current;
    const img = imgRef.current;
    if (!canvas || !img || naturalSize.w === 0) return;

    const maxDisplayWidth = Math.min(640, canvas.parentElement?.clientWidth || 640);
    const scale = Math.min(1, maxDisplayWidth / naturalSize.w);
    const width = Math.max(1, Math.round(naturalSize.w * scale));
    const height = Math.max(1, Math.round(naturalSize.h * scale));

    canvas.width = width;
    canvas.height = height;
    setDisplayScale(scale);

    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    ctx.clearRect(0, 0, width, height);
    ctx.drawImage(img, 0, 0, width, height);

    if (box) {
      const rx = Math.min(box.startX, box.endX);
      const ry = Math.min(box.startY, box.endY);
      const rw = Math.abs(box.endX - box.startX);
      const rh = Math.abs(box.endY - box.startY);

      if (rw > 4 && rh > 4) {
        ctx.fillStyle = 'rgba(10, 14, 22, 0.58)';
        ctx.fillRect(0, 0, width, height);
        ctx.drawImage(
          img,
          rx / scale,
          ry / scale,
          rw / scale,
          rh / scale,
          rx,
          ry,
          rw,
          rh,
        );
        ctx.strokeStyle = '#38bdf8';
        ctx.lineWidth = 2;
        ctx.strokeRect(rx, ry, rw, rh);
      }
    }
  }, [naturalSize, box, isVideo]);

  const pointerPos = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const canvas = canvasRef.current!;
    const rect = canvas.getBoundingClientRect();
    return {
      x: Math.max(0, Math.min(canvas.width, ((e.clientX - rect.left) / rect.width) * canvas.width)),
      y: Math.max(0, Math.min(canvas.height, ((e.clientY - rect.top) / rect.height) * canvas.height)),
    };
  };

  if (isVideo) {
    return (
      <div className="media-preview-box">
        <video controls src={previewUrl} className="video-preview" />
        <p className="muted small">
          Worker backend akan mengekstrak 3 hingga 5 keyframe paling tajam pada titik pergantian adegan secara otomatis.
        </p>
      </div>
    );
  }

  return (
    <div className="crop-stage">
      <div className="crop-stage__toolbar">
        <span className="crop-stage__hint">
          <Crop size={15} /> Seret pada gambar untuk memotong teks meme, bingkai putih, atau watermark
        </span>
        {crop && (
          <button
            type="button"
            className="btn btn--ghost btn--sm"
            onClick={() => {
              setBox(null);
              onCropChange(null);
            }}
          >
            <RotateCcw size={14} /> Reset Crop
          </button>
        )}
      </div>

      <div className="canvas-frame">
        <canvas
          ref={canvasRef}
          className="crop-canvas"
          onPointerDown={(e) => {
            e.currentTarget.setPointerCapture(e.pointerId);
            const p = pointerPos(e);
            setDrawing(true);
            setBox({ startX: p.x, startY: p.y, endX: p.x, endY: p.y });
          }}
          onPointerMove={(e) => {
            if (!drawing || !box) return;
            const p = pointerPos(e);
            setBox({ ...box, endX: p.x, endY: p.y });
          }}
          onPointerUp={() => {
            setDrawing(false);
            if (!box || displayScale <= 0) return;
            const rx = Math.min(box.startX, box.endX);
            const ry = Math.min(box.startY, box.endY);
            const rw = Math.abs(box.endX - box.startX);
            const rh = Math.abs(box.endY - box.startY);
            if (rw < 10 || rh < 10) {
              setBox(null);
              onCropChange(null);
              return;
            }
            onCropChange({
              x: Math.round(rx / displayScale),
              y: Math.round(ry / displayScale),
              w: Math.round(rw / displayScale),
              h: Math.round(rh / displayScale),
            });
          }}
        />
      </div>

      <div className="crop-meta">
        <span>Resolusi Asli: {naturalSize.w} × {naturalSize.h}px</span>
        <span>
          {crop
            ? `Area Crop Aktif: ${crop.w} × ${crop.h}px (x=${crop.x}, y=${crop.y})`
            : 'Tanpa crop manual (auto-trim border & deteksi OCR tetap aktif)'}
        </span>
      </div>
    </div>
  );
}
