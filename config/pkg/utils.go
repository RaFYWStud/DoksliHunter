package pkg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"math"
	"math/bits"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

func DetectMediaType(header []byte) (string, string, error) {
	if len(header) < 12 {
		return "", "", ErrUnsupportedMedia("file terlalu kecil atau rusak")
	}

	if bytes.HasPrefix(header, []byte{0xFF, 0xD8, 0xFF}) {
		return "image", "image/jpeg", nil
	}
	if bytes.HasPrefix(header, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return "image", "image/png", nil
	}
	if bytes.HasPrefix(header, []byte("RIFF")) && bytes.Equal(header[8:12], []byte("WEBP")) {
		return "image", "image/webp", nil
	}

	if len(header) >= 12 && bytes.Equal(header[4:8], []byte("ftyp")) {
		brand := string(header[8:12])
		if strings.HasPrefix(brand, "qt") {
			return "video", "video/quicktime", nil
		}
		return "video", "video/mp4", nil
	}
	if bytes.HasPrefix(header, []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		return "video", "video/webm", nil
	}

	detected := http.DetectContentType(header)
	switch detected {
	case "image/jpeg", "image/png", "image/webp":
		return "image", detected, nil
	case "video/mp4", "video/webm":
		return "video", detected, nil
	default:
		return "", "", ErrUnsupportedMedia(fmt.Sprintf("format file tidak didukung (%s)", detected))
	}
}

func DecodeImage(data []byte) (image.Image, string, error) {
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}
	return img, format, nil
}

func EncodeJPEG(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if quality <= 0 || quality > 100 {
		quality = 90
	}
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func CropImage(img image.Image, x, y, w, h int) image.Image {
	if w <= 0 || h <= 0 {
		return img
	}
	b := img.Bounds()
	x0 := clampInt(b.Min.X+x, b.Min.X, b.Max.X-1)
	y0 := clampInt(b.Min.Y+y, b.Min.Y, b.Max.Y-1)
	x1 := clampInt(x0+w, x0+1, b.Max.X)
	y1 := clampInt(y0+h, y0+1, b.Max.Y)

	dst := image.NewRGBA(image.Rect(0, 0, x1-x0, y1-y0))
	xdraw.Copy(dst, image.Point{}, img, image.Rect(x0, y0, x1, y1), xdraw.Src, nil)
	return dst
}

func AutoTrimBorders(img image.Image) (image.Image, bool) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 16 || h < 16 {
		return img, false
	}

	top := 0
	for y := b.Min.Y; y < b.Max.Y-8; y++ {
		if !isSolidBorderRow(img, y, b.Min.X, b.Max.X) {
			break
		}
		top++
	}

	bottom := 0
	for y := b.Max.Y - 1; y > b.Min.Y+top+8; y-- {
		if !isSolidBorderRow(img, y, b.Min.X, b.Max.X) {
			break
		}
		bottom++
	}

	left := 0
	for x := b.Min.X; x < b.Max.X-8; x++ {
		if !isSolidBorderCol(img, x, b.Min.Y+top, b.Max.Y-bottom) {
			break
		}
		left++
	}

	right := 0
	for x := b.Max.X - 1; x > b.Min.X+left+8; x-- {
		if !isSolidBorderCol(img, x, b.Min.Y+top, b.Max.Y-bottom) {
			break
		}
		right++
	}

	newW := w - left - right
	newH := h - top - bottom
	if (top == 0 && bottom == 0 && left == 0 && right == 0) || newW*4 < w || newH*4 < h {
		return img, false
	}

	return CropImage(img, left, top, newW, newH), true
}

func NormalizeImage(img image.Image, maxDim int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxDim && h <= maxDim || maxDim <= 0 {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.Copy(dst, image.Point{}, img, b, xdraw.Src, nil)
		return dst
	}

	scale := float64(maxDim) / float64(maxInt(w, h))
	nw := maxInt(1, int(math.Round(float64(w)*scale)))
	nh := maxInt(1, int(math.Round(float64(h)*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Over, nil)
	return dst
}

func FlipHorizontal(img image.Image) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(w-1-x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func DetectMemeCaptionBands(img image.Image) (bool, int, int) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 32 || h < 64 {
		return false, 0, 0
	}

	maxScan := h / 4
	topBand := 0
	for y := b.Min.Y; y < b.Min.Y+maxScan; y++ {
		if rowHasHighContrastCaption(img, y, b.Min.X, b.Max.X) {
			topBand = (y - b.Min.Y) + 1
		}
	}
	bottomBand := 0
	for y := b.Max.Y - 1; y >= b.Max.Y-maxScan; y-- {
		if rowHasHighContrastCaption(img, y, b.Min.X, b.Max.X) {
			bottomBand = (b.Max.Y - y)
		}
	}

	if topBand < 8 {
		topBand = 0
	}
	if bottomBand < 8 {
		bottomBand = 0
	}
	return topBand > 0 || bottomBand > 0, topBand, bottomBand
}

func ComputeDHash(img image.Image) string {
	gray := resizeGray(img, 9, 8)
	var hash uint64
	bit := 0
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			left := gray[y*9+x]
			right := gray[y*9+x+1]
			if left > right {
				hash |= 1 << uint(bit)
			}
			bit++
		}
	}
	return fmt.Sprintf("%016x", hash)
}

func ComputePHash(img image.Image) string {
	const size = 32
	gray := resizeGray(img, size, size)
	dct := make([]float64, 64)
	idx := 0
	for u := 0; u < 8; u++ {
		for v := 0; v < 8; v++ {
			var sum float64
			for x := 0; x < size; x++ {
				cu := math.Cos(float64(2*x+1) * float64(u) * math.Pi / (2 * size))
				for y := 0; y < size; y++ {
					cv := math.Cos(float64(2*y+1) * float64(v) * math.Pi / (2 * size))
					sum += gray[y*size+x] * cu * cv
				}
			}
			dct[idx] = sum
			idx++
		}
	}

	var mean float64
	for i := 1; i < 64; i++ {
		mean += dct[i]
	}
	mean /= 63.0

	var hash uint64
	for i := 1; i < 64; i++ {
		if dct[i] > mean {
			hash |= 1 << uint(i)
		}
	}
	return fmt.Sprintf("%016x", hash)
}

func HammingDistanceHex(a, b string) (int, error) {
	if len(a) == 0 || len(b) == 0 {
		return 64, nil
	}
	va, err := strconv.ParseUint(a, 16, 64)
	if err != nil {
		return 64, err
	}
	vb, err := strconv.ParseUint(b, 16, 64)
	if err != nil {
		return 64, err
	}
	return bits.OnesCount64(va ^ vb), nil
}

func ComputeVisualEmbedding(img image.Image) []float32 {
	const grid = 8
	dst := image.NewRGBA(image.Rect(0, 0, grid, grid))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Over, nil)

	vec := make([]float32, 64)
	var sumSq float64
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			var rSum, gSum, bSum, lSum float64
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					c := dst.RGBAAt(x*2+dx, y*2+dy)
					rf := float64(c.R) / 255.0
					gf := float64(c.G) / 255.0
					bf := float64(c.B) / 255.0
					rSum += rf
					gSum += gf
					bSum += bf
					lSum += 0.299*rf + 0.587*gf + 0.114*bf
				}
			}
			base := (y*4 + x) * 4
			vec[base] = float32(rSum / 4.0)
			vec[base+1] = float32(gSum / 4.0)
			vec[base+2] = float32(bSum / 4.0)
			vec[base+3] = float32(lSum / 4.0)
			for k := 0; k < 4; k++ {
				v := float64(vec[base+k])
				sumSq += v * v
			}
		}
	}

	norm := math.Sqrt(sumSq)
	if norm > 0 {
		for i := range vec {
			vec[i] = float32(float64(vec[i]) / norm)
		}
	}
	return vec
}

func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		fa := float64(a[i])
		fb := float64(b[i])
		dot += fa * fb
		na += fa * fa
		nb += fb * fb
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func FormatVectorLiteral(vec []float32) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.FormatFloat(float64(v), 'f', 6, 32))
	}
	sb.WriteByte(']')
	return sb.String()
}

func MarshalEmbedding(vec []float32) string {
	b, err := json.Marshal(vec)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func UnmarshalEmbedding(raw string) []float32 {
	var vec []float32
	_ = json.Unmarshal([]byte(raw), &vec)
	return vec
}

func ExtractDomain(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	return strings.TrimPrefix(host, "www.")
}

func IsIllustrationStyle(img image.Image) bool {
	const sampleSize = 32
	dst := image.NewRGBA(image.Rect(0, 0, sampleSize, sampleSize))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Over, nil)

	flatPixels := 0
	total := sampleSize * (sampleSize - 1)
	for y := 0; y < sampleSize; y++ {
		for x := 0; x < sampleSize-1; x++ {
			c1 := dst.RGBAAt(x, y)
			c2 := dst.RGBAAt(x+1, y)
			diff := absInt(int(c1.R)-int(c2.R)) + absInt(int(c1.G)-int(c2.G)) + absInt(int(c1.B)-int(c2.B))
			if diff <= 12 {
				flatPixels++
			}
		}
	}
	return float64(flatPixels)/float64(total) >= 0.72
}

func resizeGray(img image.Image, w, h int) []float64 {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Over, nil)
	out := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := dst.RGBAAt(x, y)
			out[y*w+x] = 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
		}
	}
	return out
}

func isSolidBorderRow(img image.Image, y, xMin, xMax int) bool {
	ref := color.RGBAModel.Convert(img.At(xMin, y)).(color.RGBA)
	if !isBorderTone(ref) {
		return false
	}
	step := maxInt(1, (xMax-xMin)/32)
	for x := xMin; x < xMax; x += step {
		c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
		if colorDist(c, ref) > 28 {
			return false
		}
	}
	return true
}

func isSolidBorderCol(img image.Image, x, yMin, yMax int) bool {
	ref := color.RGBAModel.Convert(img.At(x, yMin)).(color.RGBA)
	if !isBorderTone(ref) {
		return false
	}
	step := maxInt(1, (yMax-yMin)/32)
	for y := yMin; y < yMax; y += step {
		c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
		if colorDist(c, ref) > 28 {
			return false
		}
	}
	return true
}

func isBorderTone(c color.RGBA) bool {
	luma := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
	return luma <= 24 || luma >= 232
}

func rowHasHighContrastCaption(img image.Image, y, xMin, xMax int) bool {
	step := maxInt(1, (xMax-xMin)/64)
	whiteHits := 0
	transitions := 0
	prevDark := false
	samples := 0
	for x := xMin; x < xMax; x += step {
		c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
		luma := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
		if luma >= 242 {
			whiteHits++
		}
		isDark := luma <= 40
		if samples > 0 && isDark != prevDark {
			transitions++
		}
		prevDark = isDark
		samples++
	}
	return samples > 0 && whiteHits >= 2 && transitions >= 4
}

func colorDist(a, b color.RGBA) int {
	return absInt(int(a.R)-int(b.R)) + absInt(int(a.G)-int(b.G)) + absInt(int(a.B)-int(b.B))
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func clampInt(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
