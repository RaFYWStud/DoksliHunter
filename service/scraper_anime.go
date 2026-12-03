package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"doksli-hunter/config/pkg"
	"doksli-hunter/contract"
)

func searchSauceNAO(ctx context.Context, client *http.Client, apiKey string, imgBytes []byte) ([]contract.RawCandidate, error) {
	if apiKey == "" || len(imgBytes) == 0 {
		return nil, nil
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "query.jpg")
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(imgBytes); err != nil {
		return nil, err
	}
	_ = writer.Close()

	endpoint := fmt.Sprintf("https://saucenao.com/search.php?output_type=2&numres=5&api_key=%s", url.QueryEscape(apiKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := client.Do(req)
	if err != nil {
		log.Printf("saucenao request failure: %v", err)
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("saucenao status %d", resp.StatusCode)
	}

	var payload struct {
		Results []struct {
			Header struct {
				Similarity string `json:"similarity"`
				Thumbnail  string `json:"thumbnail"`
			} `json:"header"`
			Data struct {
				ExtURLs []string `json:"ext_urls"`
				Title   string   `json:"title"`
				Source  string   `json:"source"`
			} `json:"data"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, err
	}

	var candidates []contract.RawCandidate
	for _, r := range payload.Results {
		if len(r.Data.ExtURLs) == 0 {
			continue
		}
		targetURL := r.Data.ExtURLs[0]
		title := strings.TrimSpace(r.Data.Title)
		if title == "" {
			title = r.Data.Source
		}
		candidates = append(candidates, contract.RawCandidate{
			SourceURL:    targetURL,
			Domain:       pkg.ExtractDomain(targetURL),
			Title:        title,
			ThumbnailURL: r.Header.Thumbnail,
			EngineSource: "saucenao",
			ContextScore: 0.90,
		})
	}
	return candidates, nil
}

func searchTraceMoe(ctx context.Context, client *http.Client, apiKey string, imgBytes []byte) ([]contract.RawCandidate, error) {
	if len(imgBytes) == 0 {
		return nil, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.trace.moe/search?anilistInfo", bytes.NewReader(imgBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "image/jpeg")
	if apiKey != "" {
		req.Header.Set("x-trace-key", apiKey)
	}

	resp, err := client.Do(req)
	if err != nil {
		log.Printf("tracemoe request failure: %v", err)
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("tracemoe status %d", resp.StatusCode)
	}

	var payload struct {
		Result []struct {
			Anilist struct {
				ID    int `json:"id"`
				Title struct {
					Romaji  string `json:"romaji"`
					English string `json:"english"`
				} `json:"title"`
			} `json:"anilist"`
			Episode    any     `json:"episode"`
			Similarity float64 `json:"similarity"`
			Image      string  `json:"image"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, err
	}

	var candidates []contract.RawCandidate
	for i, r := range payload.Result {
		if i >= 4 || r.Similarity < 0.80 || r.Anilist.ID == 0 {
			continue
		}
		title := r.Anilist.Title.English
		if title == "" {
			title = r.Anilist.Title.Romaji
		}
		srcURL := fmt.Sprintf("https://anilist.co/anime/%d", r.Anilist.ID)
		candidates = append(candidates, contract.RawCandidate{
			SourceURL:    srcURL,
			Domain:       "anilist.co",
			Title:        fmt.Sprintf("%s (Episode %v)", title, r.Episode),
			ThumbnailURL: r.Image,
			EngineSource: "trace.moe",
			ContextScore: r.Similarity,
			Width:        1920,
			Height:       1080,
			EstimatedDate: time.Now().UTC().Format("2006-01-02"),
		})
	}
	return candidates, nil
}
