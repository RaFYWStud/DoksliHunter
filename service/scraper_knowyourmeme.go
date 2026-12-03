package service

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"doksli-hunter/config/pkg"
	"doksli-hunter/contract"

	"github.com/gocolly/colly/v2"
)

func scrapeKnowYourMeme(ctx context.Context, query string, timeout time.Duration) ([]contract.RawCandidate, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}

	c := colly.NewCollector(
		colly.AllowedDomains("knowyourmeme.com", "www.knowyourmeme.com"),
		colly.UserAgent("DoksliHunterBot/1.0 (+https://github.com/doksli-hunter)"),
	)
	c.SetRequestTimeout(timeout)

	var (
		mu         sync.Mutex
		candidates []contract.RawCandidate
	)

	c.OnHTML("table.entry_list td a, .entry-grid-body a.photo", func(e *colly.HTMLElement) {
		select {
		case <-ctx.Done():
			return
		default:
		}
		href := strings.TrimSpace(e.Attr("href"))
		if href == "" || !strings.Contains(href, "/memes/") {
			return
		}
		fullURL := e.Request.AbsoluteURL(href)
		if fullURL == "" {
			return
		}
		imgSrc := e.ChildAttr("img", "data-src")
		if imgSrc == "" {
			imgSrc = e.ChildAttr("img", "src")
		}
		title := strings.TrimSpace(e.Attr("title"))
		if title == "" {
			title = strings.TrimSpace(e.ChildAttr("img", "alt"))
		}
		if title == "" {
			title = strings.TrimSpace(e.Text)
		}

		mu.Lock()
		if len(candidates) < 5 {
			candidates = append(candidates, contract.RawCandidate{
				SourceURL:       fullURL,
				Domain:          pkg.ExtractDomain(fullURL),
				Title:           title,
				ThumbnailURL:    imgSrc,
				EngineSource:    "knowyourmeme",
				ContextScore:    0.85,
				OCRTextDetected: false,
			})
		}
		mu.Unlock()
	})

	c.OnError(func(r *colly.Response, err error) {
		status := 0
		if r != nil {
			status = r.StatusCode
		}
		log.Printf("knowyourmeme scraper failure status=%d err=%v", status, err)
	})

	searchURL := fmt.Sprintf("https://knowyourmeme.com/search?q=%s", url.QueryEscape(cleanSearchQuery(query)))
	if err := c.Visit(searchURL); err != nil {
		log.Printf("knowyourmeme visit error: %v", err)
		return nil, err
	}
	return candidates, nil
}

func cleanSearchQuery(q string) string {
	fields := strings.Fields(q)
	if len(fields) > 8 {
		fields = fields[:8]
	}
	return strings.Join(fields, " ")
}
