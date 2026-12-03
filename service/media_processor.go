package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"doksli-hunter/config"
	"doksli-hunter/config/pkg"
	"doksli-hunter/contract"
)

type mediaProcessor struct {
	ffmpegPath    string
	tesseractPath string
	tempDir       string
}

func NewMediaProcessor(cfg *config.Config) contract.MediaProcessor {
	return &mediaProcessor{
		ffmpegPath:    cfg.FFmpegPath,
		tesseractPath: cfg.TesseractPath,
		tempDir:       cfg.TempDir,
	}
}

func (m *mediaProcessor) HasFFmpeg() bool {
	_, err := exec.LookPath(m.ffmpegPath)
	return err == nil
}

func (m *mediaProcessor) HasTesseract() bool {
	_, err := exec.LookPath(m.tesseractPath)
	return err == nil
}

func (m *mediaProcessor) Preprocess(ctx context.Context, input contract.PreprocessInput) (*contract.PreprocessOutput, error) {
	if input.MediaType == "video" {
		return m.preprocessVideo(ctx, input)
	}
	return m.preprocessImage(ctx, input)
}

func (m *mediaProcessor) preprocessImage(ctx context.Context, input contract.PreprocessInput) (*contract.PreprocessOutput, error) {
	img, _, err := pkg.DecodeImage(input.Data)
	if err != nil {
		return nil, pkg.ErrBadRequest("gagal membaca file gambar", err)
	}

	if input.CropW > 0 && input.CropH > 0 {
		img = pkg.CropImage(img, input.CropX, input.CropY, input.CropW, input.CropH)
	}

	trimmedImg, borderTrimmed := pkg.AutoTrimBorders(img)
	normalized := pkg.NormalizeImage(trimmedImg, 1280)
	bounds := normalized.Bounds()

	cleanBytes, err := pkg.EncodeJPEG(normalized, 90)
	if err != nil {
		return nil, pkg.ErrInternal("gagal mengenkode gambar bersih", err)
	}

	ocrDetected, ocrSample, ocrCropped := m.detectAndMaskOCR(ctx, normalized, cleanBytes)
	flippedImg := pkg.FlipHorizontal(normalized)
	flippedBytes, _ := pkg.EncodeJPEG(flippedImg, 88)

	isIllust := pkg.IsIllustrationStyle(normalized)
	if input.StyleHint == "illustration" || input.StyleHint == "anime" {
		isIllust = true
	} else if input.StyleHint == "photo" {
		isIllust = false
	}

	return &contract.PreprocessOutput{
		MediaType:       "image",
		MimeType:        input.MimeType,
		Width:           bounds.Dx(),
		Height:          bounds.Dy(),
		PHash:           pkg.ComputePHash(normalized),
		DHash:           pkg.ComputeDHash(normalized),
		Embedding:       pkg.ComputeVisualEmbedding(normalized),
		OCRTextDetected: ocrDetected,
		OCRTextSample:   ocrSample,
		BorderTrimmed:   borderTrimmed,
		IsIllustration:  isIllust,
		CleanImageBytes: cleanBytes,
		OCRCroppedBytes: ocrCropped,
		FlippedBytes:    flippedBytes,
	}, nil
}

func (m *mediaProcessor) preprocessVideo(ctx context.Context, input contract.PreprocessInput) (*contract.PreprocessOutput, error) {
	keyframes, err := m.extractVideoKeyframes(ctx, input)
	if err != nil || len(keyframes) == 0 {
		fallbackImg := synthesizeVideoFallbackImage(input.Data)
		fallbackBytes, _ := pkg.EncodeJPEG(fallbackImg, 85)
		keyframes = [][]byte{fallbackBytes}
	}

	primaryImg, _, err := pkg.DecodeImage(keyframes[0])
	if err != nil {
		primaryImg = synthesizeVideoFallbackImage(input.Data)
		keyframes[0], _ = pkg.EncodeJPEG(primaryImg, 85)
	}

	if input.CropW > 0 && input.CropH > 0 {
		primaryImg = pkg.CropImage(primaryImg, input.CropX, input.CropY, input.CropW, input.CropH)
	}
	trimmedImg, borderTrimmed := pkg.AutoTrimBorders(primaryImg)
	normalized := pkg.NormalizeImage(trimmedImg, 1280)
	cleanBytes, _ := pkg.EncodeJPEG(normalized, 90)
	ocrDetected, ocrSample, ocrCropped := m.detectAndMaskOCR(ctx, normalized, cleanBytes)
	flippedBytes, _ := pkg.EncodeJPEG(pkg.FlipHorizontal(normalized), 88)
	bounds := normalized.Bounds()

	return &contract.PreprocessOutput{
		MediaType:       "video",
		MimeType:        input.MimeType,
		Width:           bounds.Dx(),
		Height:          bounds.Dy(),
		PHash:           pkg.ComputePHash(normalized),
		DHash:           pkg.ComputeDHash(normalized),
		Embedding:       pkg.ComputeVisualEmbedding(normalized),
		OCRTextDetected: ocrDetected,
		OCRTextSample:   ocrSample,
		BorderTrimmed:   borderTrimmed,
		IsIllustration:  pkg.IsIllustrationStyle(normalized),
		CleanImageBytes: cleanBytes,
		OCRCroppedBytes: ocrCropped,
		FlippedBytes:    flippedBytes,
		Keyframes:       keyframes,
	}, nil
}

func (m *mediaProcessor) detectAndMaskOCR(ctx context.Context, img image.Image, jpegBytes []byte) (bool, string, []byte) {
	var textSample string
	if m.HasTesseract() {
		if out, err := m.runTesseract(ctx, jpegBytes); err == nil {
			textSample = strings.TrimSpace(out)
		}
	}

	hasBands, topBand, bottomBand := pkg.DetectMemeCaptionBands(img)
	hasOCR := len(textSample) >= 4 || hasBands

	var croppedBytes []byte
	if hasBands {
		b := img.Bounds()
		yStart := topBand
		newH := b.Dy() - topBand - bottomBand
		if newH >= b.Dy()/3 {
			cropped := pkg.CropImage(img, 0, yStart, b.Dx(), newH)
			croppedBytes, _ = pkg.EncodeJPEG(cropped, 90)
		}
	}

	return hasOCR, textSample, croppedBytes
}

func (m *mediaProcessor) runTesseract(ctx context.Context, jpegBytes []byte) (string, error) {
	tmpFile, err := os.CreateTemp("", "doksli-ocr-*.jpg")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)
	if _, err := tmpFile.Write(jpegBytes); err != nil {
		_ = tmpFile.Close()
		return "", err
	}
	_ = tmpFile.Close()

	runCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, m.tesseractPath, tmpPath, "stdout", "--psm", "6")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (m *mediaProcessor) extractVideoKeyframes(ctx context.Context, input contract.PreprocessInput) ([][]byte, error) {
	if !m.HasFFmpeg() {
		return extractEmbeddedJPEGs(input.Data), nil
	}

	videoPath := input.FilePath
	cleanupVideo := false
	if videoPath == "" {
		tmpVideo, err := os.CreateTemp("", "doksli-vid-*")
		if err != nil {
			return nil, err
		}
		videoPath = tmpVideo.Name()
		cleanupVideo = true
		_, _ = tmpVideo.Write(input.Data)
		_ = tmpVideo.Close()
	}
	if cleanupVideo {
		defer os.Remove(videoPath)
	}

	frameDir, err := os.MkdirTemp("", "doksli-frames-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(frameDir)

	pattern := filepath.Join(frameDir, "kf_%02d.jpg")
	runCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		runCtx,
		m.ffmpegPath,
		"-y",
		"-i", videoPath,
		"-vf", "select='gt(scene,0.28)',scale=min(1280\\,iw):-2",
		"-vsync", "vfr",
		"-frames:v", "8",
		pattern,
	)
	_ = cmd.Run()

	files, _ := filepath.Glob(filepath.Join(frameDir, "kf_*.jpg"))
	if len(files) < 3 {
		cmdFallback := exec.CommandContext(
			runCtx,
			m.ffmpegPath,
			"-y",
			"-i", videoPath,
			"-vf", "fps=1,scale=min(1280\\,iw):-2",
			"-frames:v", "5",
			pattern,
		)
		_ = cmdFallback.Run()
		files, _ = filepath.Glob(filepath.Join(frameDir, "kf_*.jpg"))
	}

	type scoredFrame struct {
		bytes     []byte
		sharpness float64
	}
	scored := make([]scoredFrame, 0, len(files))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		img, _, err := pkg.DecodeImage(raw)
		if err != nil {
			continue
		}
		scored = append(scored, scoredFrame{
			bytes:     raw,
			sharpness: measureImageSharpness(img),
		})
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].sharpness > scored[j].sharpness
	})
	if len(scored) > 5 {
		scored = scored[:5]
	}

	out := make([][]byte, 0, len(scored))
	for _, s := range scored {
		out = append(out, s.bytes)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no keyframes extracted")
	}
	return out, nil
}

func measureImageSharpness(img image.Image) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 4 || h < 4 {
		return 0
	}
	stepX := max(1, w/64)
	stepY := max(1, h/64)
	var sum float64
	var count int
	for y := b.Min.Y + stepY; y < b.Max.Y-stepY; y += stepY {
		for x := b.Min.X + stepX; x < b.Max.X-stepX; x += stepX {
			c := lumaAt(img, x, y)
			dx := lumaAt(img, x+stepX, y) - c
			dy := lumaAt(img, x, y+stepY) - c
			sum += dx*dx + dy*dy
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func lumaAt(img image.Image, x, y int) float64 {
	r, g, b, _ := img.At(x, y).RGBA()
	return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 256.0
}

func extractEmbeddedJPEGs(data []byte) [][]byte {
	start := bytes.Index(data, []byte{0xFF, 0xD8, 0xFF})
	if start == -1 {
		return nil
	}
	end := bytes.Index(data[start:], []byte{0xFF, 0xD9})
	if end == -1 || end < 64 {
		return nil
	}
	jpegBytes := data[start : start+end+2]
	if _, _, err := pkg.DecodeImage(jpegBytes); err != nil {
		return nil
	}
	return [][]byte{jpegBytes}
}

func synthesizeVideoFallbackImage(data []byte) image.Image {
	digest := sha256.Sum256(data)
	img := image.NewRGBA(image.Rect(0, 0, 128, 72))
	for y := 0; y < 72; y++ {
		for x := 0; x < 128; x++ {
			idx := ((y/9)*16 + (x / 8)) % 32
			seed := binary.BigEndian.Uint16([]byte{digest[idx], digest[(idx+1)%32]})
			r := uint8((int(seed>>8) + x*3) % 256)
			g := uint8((int(seed&0xff) + y*5) % 256)
			b := uint8((int(digest[(idx+7)%32]) + x + y) % 256)
			img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}
