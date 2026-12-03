package pkg

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"
)

func TestDetectMediaTypeMagicBytes(t *testing.T) {
	tests := []struct {
		name     string
		header   []byte
		wantType string
		wantMime string
		wantErr  bool
	}{
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0, 0, 0, 0, 0, 0, 0}, "image", "image/jpeg", false},
		{"png", []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}, "image", "image/png", false},
		{"webp", []byte("RIFF\x00\x00\x00\x00WEBP"), "image", "image/webp", false},
		{"mp4", []byte{0, 0, 0, 20, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, "video", "video/mp4", false},
		{"mov", []byte{0, 0, 0, 20, 'f', 't', 'y', 'p', 'q', 't', ' ', ' '}, "video", "video/quicktime", false},
		{"webm", []byte{0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42, 0x86, 0x81, 0x01, 0x42, 0xF7, 0x81}, "video", "video/webm", false},
		{"text_rejected", []byte("<html>not an image</html>"), "", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mediaType, mimeType, err := DetectMediaType(tc.header)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %s", tc.name)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if mediaType != tc.wantType || mimeType != tc.wantMime {
				t.Fatalf("got (%s, %s), want (%s, %s)", mediaType, mimeType, tc.wantType, tc.wantMime)
			}
		})
	}
}

func TestTokenSignAndVerify(t *testing.T) {
	token, err := GenerateToken("secret-key", "tester", time.Minute)
	if err != nil {
		t.Fatalf("generate token failed: %v", err)
	}
	claims, err := VerifyToken("secret-key", token)
	if err != nil {
		t.Fatalf("verify token failed: %v", err)
	}
	if claims.Subject != "tester" {
		t.Fatalf("got subject %s, want tester", claims.Subject)
	}

	if _, err := VerifyToken("wrong-secret", token); err == nil {
		t.Fatal("expected verification failure for wrong secret")
	}

	expired, _ := GenerateToken("secret-key", "tester", -time.Minute)
	if _, err := VerifyToken("secret-key", expired); err == nil {
		t.Fatal("expected expired token error")
	}
}

func TestBorderTrimHashesAndEmbeddingSimilarity(t *testing.T) {
	base := image.NewRGBA(image.Rect(0, 0, 120, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 120; x++ {
			if x < 16 || x >= 104 || y < 16 || y >= 104 {
				base.Set(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
				continue
			}
			base.Set(x, y, color.RGBA{R: uint8((x * 3) % 256), G: uint8((y * 5) % 256), B: 140, A: 255})
		}
	}

	trimmed, didTrim := AutoTrimBorders(base)
	if !didTrim {
		t.Fatal("expected white meme border to be trimmed")
	}
	if trimmed.Bounds().Dx() != 88 || trimmed.Bounds().Dy() != 88 {
		t.Fatalf("unexpected trimmed size: %v", trimmed.Bounds())
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, trimmed); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	decoded, _, err := DecodeImage(buf.Bytes())
	if err != nil {
		t.Fatalf("decode image: %v", err)
	}

	h1 := ComputePHash(trimmed)
	h2 := ComputePHash(decoded)
	dist, err := HammingDistanceHex(h1, h2)
	if err != nil || dist != 0 {
		t.Fatalf("expected zero phash distance for identical image, got dist=%d err=%v", dist, err)
	}

	emb1 := ComputeVisualEmbedding(trimmed)
	emb2 := ComputeVisualEmbedding(decoded)
	sim := CosineSimilarity(emb1, emb2)
	if sim < 0.99 {
		t.Fatalf("expected cosine similarity >= 0.99, got %f", sim)
	}
}
