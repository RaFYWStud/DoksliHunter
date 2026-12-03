package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"doksli-hunter/config"
	"doksli-hunter/config/pkg"
	"doksli-hunter/contract"
	"doksli-hunter/database/model"
)

var (
	reTitleTag    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reMetaProp    = regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["']([^"']+)["'][^>]+content=["']([^"']+)["']`)
	reMetaRev     = regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']+)["'][^>]+(?:property|name)=["']([^"']+)["']`)
	reTimeElem    = regexp.MustCompile(`(?is)<time[^>]+datetime=["']([^"']+)["']`)
	reDateJSONLD  = regexp.MustCompile(`"(?:datePublished|uploadDate|dateCreated)"\s*:\s*"([^"]+)"`)
	reISODateOnly = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
)

type verificationEngine struct {
	cfg           *config.Config
	client        *http.Client
	authorityRepo contract.DomainAuthorityRepository
	metricsRepo   contract.MetricsRepository
}

func NewVerificationEngine(
	cfg *config.Config,
	authorityRepo contract.DomainAuthorityRepository,
	metricsRepo contract.MetricsRepository,
) contract.VerificationEngine {
	return &verificationEngine{
		cfg:           cfg,
		client:        &http.Client{Timeout: 4 * time.Second},
		authorityRepo: authorityRepo,
		metricsRepo:   metricsRepo,
	}
}

func (v *verificationEngine) VerifyAndScore(
	ctx context.Context,
	job *model.SearchJob,
	pre *contract.PreprocessOutput,
	raw []contract.RawCandidate,
) ([]model.CandidateResult, float64, error) {
	if len(raw) == 0 {
		return []model.CandidateResult{}, 0, nil
	}

	enriched := v.enrichCandidates(ctx, raw)
	deduped := v.deduplicateCandidates(enriched)

	domains := make([]string, 0, len(deduped))
	seenDomains := make(map[string]struct{})
	for _, c := range deduped {
		if c.Domain == "" {
			continue
		}
		if _, ok := seenDomains[c.Domain]; !ok {
			seenDomains[c.Domain] = struct{}{}
			domains = append(domains, c.Domain)
		}
	}

	authorityMap := map[string]model.DomainAuthority{}
	if v.authorityRepo != nil {
		if m, err := v.authorityRepo.GetWeightMap(ctx, domains); err == nil {
			authorityMap = m
		}
	}

	earliestDate, newestDate := dateRange(deduped)
	inputArea := max(1, pre.Width*pre.Height)
	inputRatio := aspectRatio(pre.Width, pre.Height)

	results := make([]model.CandidateResult, 0, len(deduped))
	for _, c := range deduped {
		score, authScore, reasons := computePurityBreakdown(c, authorityMap, earliestDate, newestDate, inputArea, inputRatio)
		resStr := ""
		if c.Width > 0 && c.Height > 0 {
			resStr = fmt.Sprintf("%dx%d", c.Width, c.Height)
		}
		results = append(results, model.CandidateResult{
			JobID:                job.JobID,
			SourceURL:            c.SourceURL,
			Domain:               c.Domain,
			Title:                c.Title,
			ThumbnailURL:         c.ThumbnailURL,
			PurityScore:          score,
			EstimatedDate:        c.EstimatedDate,
			Resolution:           resStr,
			Width:                c.Width,
			Height:               c.Height,
			AspectRatio:          aspectRatio(c.Width, c.Height),
			OCRTextDetected:      c.OCRTextDetected,
			OCRTextCount:         c.OCRTextCount,
			PHash:                c.PHash,
			DomainAuthorityScore: authScore,
			ContextConfidence:    c.ContextScore,
			EngineSource:         c.EngineSource,
			Reasons:              reasons,
			CreatedAt:            time.Now().UTC(),
		})
	}

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].PurityScore != results[j].PurityScore {
			return results[i].PurityScore > results[j].PurityScore
		}
		return results[i].Width*results[i].Height > results[j].Width*results[j].Height
	})

	var visionCost float64
	if v.cfg.VisionLLMAPIKey != "" && len(results) >= 2 && isAmbiguousTopCandidates(results) {
		bestIdx, cost := v.verifyWithVisionLLM(ctx, job.JobID, pre.CleanImageBytes, results)
		visionCost = cost
		if bestIdx >= 0 && bestIdx < len(results) {
			results[bestIdx].VisionVerified = true
			results[bestIdx].PurityScore = min(100, results[bestIdx].PurityScore+5)
			results[bestIdx].Reasons = append(results[bestIdx].Reasons, "Dikonfirmasi oleh verifikasi kontekstual Vision LLM sebagai kandidat paling bersih")
			sort.SliceStable(results, func(i, j int) bool {
				return results[i].PurityScore > results[j].PurityScore
			})
		}
	}

	for i := range results {
		results[i].Rank = i + 1
	}

	return results, visionCost, nil
}

func (v *verificationEngine) enrichCandidates(ctx context.Context, raw []contract.RawCandidate) []contract.RawCandidate {
	limit := min(len(raw), 12)
	out := make([]contract.RawCandidate, limit)
	copy(out, raw[:limit])

	var wg sync.WaitGroup
	sem := make(chan struct{}, 5)
	for i := range out {
		if out[i].EngineSource == "local_fallback" {
			continue
		}
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			v.fetchCandidateMetadata(ctx, &out[idx])
			v.inspectCandidateThumbnail(ctx, &out[idx])
		}(i)
	}
	wg.Wait()
	return out
}

func (v *verificationEngine) fetchCandidateMetadata(ctx context.Context, cand *contract.RawCandidate) {
	if cand.SourceURL == "" {
		return
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, cand.SourceURL, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "DoksliHunter/1.0")

	resp, err := v.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return
	}
	html := string(bodyBytes)

	if cand.Title == "" {
		if m := reTitleTag.FindStringSubmatch(html); len(m) > 1 {
			cand.Title = strings.TrimSpace(m[1])
		}
	}

	for _, match := range reMetaProp.FindAllStringSubmatch(html, -1) {
		applyMetaField(cand, strings.ToLower(match[1]), strings.TrimSpace(match[2]))
	}
	for _, match := range reMetaRev.FindAllStringSubmatch(html, -1) {
		applyMetaField(cand, strings.ToLower(match[2]), strings.TrimSpace(match[1]))
	}

	if cand.EstimatedDate == "" {
		if m := reDateJSONLD.FindStringSubmatch(html); len(m) > 1 {
			cand.EstimatedDate = normalizeDateString(m[1])
		}
	}
	if cand.EstimatedDate == "" {
		if m := reTimeElem.FindStringSubmatch(html); len(m) > 1 {
			cand.EstimatedDate = normalizeDateString(m[1])
		}
	}
	if cand.Domain == "" {
		cand.Domain = pkg.ExtractDomain(cand.SourceURL)
	}
}

func (v *verificationEngine) inspectCandidateThumbnail(ctx context.Context, cand *contract.RawCandidate) {
	imgURL := cand.MediaAssetURL
	if imgURL == "" {
		imgURL = cand.ThumbnailURL
	}
	if imgURL == "" || !strings.HasPrefix(imgURL, "http") {
		return
	}

	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, imgURL, nil)
	if err != nil {
		return
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return
	}

	rawImg, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return
	}
	img, _, err := pkg.DecodeImage(rawImg)
	if err != nil {
		return
	}
	b := img.Bounds()
	if b.Dx() > cand.Width {
		cand.Width = b.Dx()
		cand.Height = b.Dy()
	}
	if cand.PHash == "" {
		cand.PHash = pkg.ComputePHash(img)
	}
	hasCaption, _, _ := pkg.DetectMemeCaptionBands(img)
	cand.OCRTextDetected = hasCaption
	if hasCaption && cand.OCRTextCount == 0 {
		cand.OCRTextCount = 2
	}
}

func applyMetaField(cand *contract.RawCandidate, key, val string) {
	switch key {
	case "og:title", "twitter:title":
		if cand.Title == "" {
			cand.Title = val
		}
	case "og:image", "twitter:image":
		if cand.ThumbnailURL == "" {
			cand.ThumbnailURL = val
		}
		if cand.MediaAssetURL == "" {
			cand.MediaAssetURL = val
		}
	case "article:published_time", "og:published_time", "date", "pubdate":
		if cand.EstimatedDate == "" {
			cand.EstimatedDate = normalizeDateString(val)
		}
	}
}

func (v *verificationEngine) deduplicateCandidates(in []contract.RawCandidate) []contract.RawCandidate {
	var clusters []contract.RawCandidate
	seenURL := make(map[string]int)

	for _, cand := range in {
		normURL := strings.TrimRight(strings.ToLower(cand.SourceURL), "/")
		if idx, exists := seenURL[normURL]; exists {
			clusters[idx] = pickPreferredCandidate(clusters[idx], cand)
			continue
		}

		merged := false
		if cand.PHash != "" {
			for i := range clusters {
				if clusters[i].PHash == "" {
					continue
				}
				dist, err := pkg.HammingDistanceHex(cand.PHash, clusters[i].PHash)
				if err == nil && dist <= v.cfg.PHashMaxDistance {
					clusters[i] = pickPreferredCandidate(clusters[i], cand)
					merged = true
					break
				}
			}
		}

		if !merged {
			seenURL[normURL] = len(clusters)
			clusters = append(clusters, cand)
		}
	}
	return clusters
}

func pickPreferredCandidate(a, b contract.RawCandidate) contract.RawCandidate {
	dateA := parseDateSafe(a.EstimatedDate)
	dateB := parseDateSafe(b.EstimatedDate)
	if !dateA.IsZero() && !dateB.IsZero() && !dateA.Equal(dateB) {
		if dateB.Before(dateA) {
			return b
		}
		return a
	}
	if dateA.IsZero() && !dateB.IsZero() {
		return b
	}
	if b.Width*b.Height > a.Width*a.Height {
		return b
	}
	return a
}

func computePurityBreakdown(
	cand contract.RawCandidate,
	authorityMap map[string]model.DomainAuthority,
	earliest, newest time.Time,
	inputArea int,
	inputRatio float64,
) (int, float64, []string) {
	var reasons []string

	ocrScore := 30.0
	if cand.OCRTextDetected {
		if cand.OCRTextCount > 2 {
			ocrScore = 4.0
		} else {
			ocrScore = 12.0
		}
		reasons = append(reasons, "Terdeteksi teks overlay/meme pada kandidat")
	} else {
		reasons = append(reasons, "Tidak terdeteksi teks overlay pada gambar kandidat")
	}

	chronoScore := 12.0
	d := parseDateSafe(cand.EstimatedDate)
	if !d.IsZero() && !earliest.IsZero() {
		if newest.Equal(earliest) {
			chronoScore = 25.0
		} else {
			span := newest.Sub(earliest).Seconds()
			offset := d.Sub(earliest).Seconds()
			ratio := 1.0 - (offset / span)
			chronoScore = 8.0 + 17.0*math.Max(0, math.Min(1, ratio))
		}
		if d.Equal(earliest) {
			reasons = append(reasons, "Tanggal publikasi paling awal di antara kandidat serupa")
		}
	}

	resScore := 10.0
	candArea := cand.Width * cand.Height
	if candArea > 0 {
		areaRatio := float64(candArea) / float64(max(1, inputArea))
		if areaRatio >= 1.2 {
			resScore = 16.0
			reasons = append(reasons, "Resolusi lebih tinggi dan bidang pandang lebih luas dari input")
		} else if areaRatio >= 0.85 {
			resScore = 12.0
		} else {
			resScore = 6.0
		}
		if candRatio := aspectRatio(cand.Width, cand.Height); candRatio > inputRatio*1.12 {
			resScore = math.Min(20.0, resScore+4.0)
		} else if areaRatio >= 1.0 {
			resScore = math.Min(20.0, resScore+4.0)
		}
	}

	authWeight := 50.0
	authCat := ""
	if da, ok := authorityMap[cand.Domain]; ok {
		authWeight = float64(da.BaseWeight) + da.FeedbackAdjustment
		authCat = da.Category
	}
	authWeight = math.Max(0, math.Min(100, authWeight))
	authScore := (authWeight / 100.0) * 15.0
	switch authCat {
	case "news", "stock", "official":
		reasons = append(reasons, fmt.Sprintf("Sumber berasal dari domain otoritas tinggi (%s)", cand.Domain))
	case "aggregator":
		reasons = append(reasons, fmt.Sprintf("Penalti otoritas domain karena terindikasi situs agregator meme (%s)", cand.Domain))
	}

	ctxConf := math.Max(0, math.Min(1, cand.ContextScore))
	if ctxConf == 0 {
		ctxConf = 0.75
	}
	ctxScore := ctxConf * 10.0

	total := int(math.Round(ocrScore + chronoScore + resScore + authScore + ctxScore))
	total = max(0, min(100, total))
	return total, authScore, reasons
}

func (v *verificationEngine) verifyWithVisionLLM(
	ctx context.Context,
	jobID string,
	cleanImg []byte,
	candidates []model.CandidateResult,
) (int, float64) {
	topN := min(len(candidates), 4)
	var listDesc strings.Builder
	for i := 0; i < topN; i++ {
		listDesc.WriteString(fmt.Sprintf("%d. %s (%s) - %s\n", i, candidates[i].Domain, candidates[i].Resolution, candidates[i].SourceURL))
	}

	reqBody := map[string]any{
		"model": v.cfg.VisionLLMModel,
		"messages": []map[string]any{
			{
				"role": "user",
				"content": []map[string]any{
					{
						"type": "text",
						"text": fmt.Sprintf("Bandingkan gambar meme ini dengan kandidat berikut dan jawab hanya angka indeks (0-%d) yang paling mungkin merupakan sumber asli tanpa teks overlay:\n%s", topN-1, listDesc.String()),
					},
					{
						"type": "image_url",
						"image_url": map[string]string{
							"url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(cleanImg),
						},
					},
				},
			},
		},
		"max_tokens": 16,
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return -1, 0
	}

	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, v.cfg.VisionLLMBaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return -1, 0
	}
	req.Header.Set("Authorization", "Bearer "+v.cfg.VisionLLMAPIKey)
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := v.client.Do(req)
	latency := time.Since(start).Milliseconds()
	cost := 0.004

	if v.metricsRepo != nil {
		_ = v.metricsRepo.Record(context.Background(), &model.APIMetric{
			JobID:     jobID,
			Provider:  "vision_llm",
			LatencyMs: latency,
			Success:   err == nil && resp != nil && resp.StatusCode < 400,
			CostUSD:   cost,
			CreatedAt: time.Now().UTC(),
		})
	}
	if err != nil || resp.StatusCode >= 400 {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return -1, 0
	}
	defer resp.Body.Close()

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil || len(parsed.Choices) == 0 {
		return -1, cost
	}
	text := strings.TrimSpace(parsed.Choices[0].Message.Content)
	for i := 0; i < topN; i++ {
		if strings.Contains(text, fmt.Sprintf("%d", i)) {
			return i, cost
		}
	}
	return -1, cost
}

func isAmbiguousTopCandidates(results []model.CandidateResult) bool {
	if len(results) < 2 {
		return false
	}
	return results[0].PurityScore-results[1].PurityScore <= 10
}

func dateRange(candidates []contract.RawCandidate) (time.Time, time.Time) {
	var earliest, newest time.Time
	for _, c := range candidates {
		d := parseDateSafe(c.EstimatedDate)
		if d.IsZero() {
			continue
		}
		if earliest.IsZero() || d.Before(earliest) {
			earliest = d
		}
		if newest.IsZero() || d.After(newest) {
			newest = d
		}
	}
	return earliest, newest
}

func parseDateSafe(raw string) time.Time {
	s := normalizeDateString(raw)
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func normalizeDateString(raw string) string {
	if m := reISODateOnly.FindString(raw); m != "" {
		return m
	}
	return ""
}

func aspectRatio(w, h int) float64 {
	if w <= 0 || h <= 0 {
		return 0
	}
	return float64(w) / float64(h)
}
