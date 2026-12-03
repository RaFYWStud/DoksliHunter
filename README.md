# Doksli Hunter

Sistem pelacakan sumber asli (**dokumen asli / doksli**) dari meme foto maupun video pendek menggunakan arsitektur **Hybrid Search API + Targeted Scraping** dengan backend **Golang (Gin + GORM + PostgreSQL/pgvector + Redis)** dan frontend **React (TypeScript + Canvas Cropper)**.

## Struktur Arsitektur

```text
├── main.go                     # Entrypoint API server & bounded worker pool
├── config/
│   ├── config.go               # Load & simpan konfigurasi aplikasi
│   ├── database/database.go    # Inisialisasi koneksi GORM + sql.DB
│   ├── middleware/             # Middleware CORS, autentikasi token, & IP rate limiter
│   └── pkg/                    # Utilitas token, error wrapper, magic-byte MIME, pHash/embedding
├── controller/                 # Registrasi endpoint REST/SSE & error helper
├── contract/                   # Kontrak/abstraksi layer Repository & Service
├── repository/                 # Implementasi repository GORM + query pgvector
├── service/                    # Preprocessing media, discovery paralel, circuit breaker & scoring
├── database/                   # Model GORM, migrasi skema/pgvector, & seed otoritas domain
└── frontend/                   # Antarmuka React TypeScript (dropzone, crop canvas, SSE, ranking)
```

## Fitur Utama Sesuai PRD

- **Preprocessing Media**: Validasi magic bytes (JPG, PNG, WEBP, MP4, MOV, WEBM), auto-trim border hitam/putih, deteksi & masking teks OCR (Tesseract + detektor caption fallback), ekstraksi 3–5 keyframe tajam video (FFmpeg scene change), serta pHash/dHash & vector embedding 64-dimensi.
- **Visual Caching & Worker Queue**: Pengecekan kemiripan visual via `pgvector` (`cosine similarity >= 0.96`) untuk cache hit instan `< 1s`, dan antrean Redis (`RPUSH/BLPOP`) dengan fallback worker pool memori lokal.
- **Hybrid Multi-Engine Discovery**: Eksekusi paralel via goroutines dengan timeout per penyedia dan **circuit breaker** untuk Google Lens (SerpAPI), Yandex Images, TinEye, KnowYourMeme (`colly`), SauceNAO, serta trace.moe, plus opsi **horizontal flip fallback**.
- **Mesin Pembobotan Kemurnian Doksli (0–100)**:
  - Ketiadaan Teks Overlay (`30%`)
  - Kronologi Publikasi (`25%`)
  - Resolusi & Bidang Pandang (`20%`)
  - Otoritas Domain (`15%`, termasuk penalti agregator meme seperti 9GAG, iFunny, Pinterest)
  - Konfirmasi Kontekstual (`10%`, plus verifikasi Vision LLM opsional untuk kandidat ambigu)
- **Keamanan & Privasi**: Batas ukuran 10 MB foto / 25 MB video, penghapusan otomatis file unggahan sementara setelah 1 jam, dan rate limiting berbasis IP pada `POST /api/v1/search`.

## Menjalankan Secara Lokal

### 1. Database & Redis (Opsional via Docker)

```bash
docker compose up -d
cp .env.example .env
```

Jika PostgreSQL/Redis belum terpasang di mesin lokal, aplikasi juga mendukung mode pengembangan lokal dengan mengatur `DB_DRIVER=sqlite` dan `REDIS_ENABLED=false` pada `.env`.

### 2. Backend Golang

```bash
go mod tidy
go test ./...
go run .
```

### 3. Frontend React

```bash
cd frontend
npm install
npm run dev
```

## Endpoint API Utama

| Metode | Endpoint | Deskripsi |
| --- | --- | --- |
| `POST` | `/api/v1/search` | Unggah media (`multipart/form-data`) + koordinat crop opsional (`crop_x`, `crop_y`, `crop_w`, `crop_h`) |
| `GET` | `/api/v1/search/:job_id` | Status job (`queued`, `preprocessing`, `discovering`, `verifying`, `completed`, `failed`) & peringkat kandidat |
| `GET` | `/api/v1/search/:job_id/events` | Stream Server-Sent Events (SSE) progres pemrosesan real-time |
| `POST` | `/api/v1/feedback` | Umpan balik pengguna (`is_doksli` / `still_edited`) untuk memperbarui bobot otoritas domain |
| `GET` | `/api/v1/stats` | Metrik KPI cache hit rate, keberhasilan pipeline, dan rata-rata biaya API |
| `GET` | `/api/v1/health` | Status kesiapan database, Redis, pgvector, FFmpeg, dan Tesseract |
