// Package owid is the library behind the owid command line:
// the HTTP client, request shaping, and the typed data models for
// Our World in Data.
//
// Two data sources: the Atom feeds for articles/research, and the
// grapher metadata API for charts. Both are public, no key required.
package owid

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultBaseURL = "https://ourworldindata.org"

// DefaultUserAgent identifies the client to Our World in Data.
const DefaultUserAgent = "owid/dev (+https://github.com/tamnd/owid-cli)"

// ErrNotFound is returned when the API signals a resource is absent.
var ErrNotFound = fmt.Errorf("not found")

// Config holds constructor parameters for Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   defaultBaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   5,
		Timeout:   30 * time.Second,
	}
}

// Client talks to Our World in Data over HTTP.
type Client struct {
	http      *http.Client
	baseURL   string
	userAgent string
	rate      time.Duration
	retries   int
	last      time.Time
}

// NewClient returns a Client configured from cfg.
func NewClient(cfg Config) *Client {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = defaultBaseURL
	}
	ua := cfg.UserAgent
	if ua == "" {
		ua = DefaultUserAgent
	}
	return &Client{
		http:      &http.Client{Timeout: cfg.Timeout},
		baseURL:   base,
		userAgent: ua,
		rate:      cfg.Rate,
		retries:   cfg.Retries,
	}
}

// get fetches rawURL with pacing and retries.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json, application/xml, text/xml, */*")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	if c.rate <= 0 {
		return
	}
	if wait := c.rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

func (c *Client) getJSON(ctx context.Context, rawURL string, v any) error {
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decode %s: %w", rawURL, err)
	}
	return nil
}

func (c *Client) getXML(ctx context.Context, rawURL string, v any) error {
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return err
	}
	if err := xml.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decode xml %s: %w", rawURL, err)
	}
	return nil
}

// ─── Atom feed ───────────────────────────────────────────────────────────────

// atomFeed is the wire type for OWID's Atom feeds.
type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	Title     cdataStr  `xml:"title"`
	ID        string    `xml:"id"`
	Link      atomLink  `xml:"link"`
	Published string    `xml:"published"`
	Authors   []author  `xml:"author"`
	Summary   cdataStr  `xml:"summary"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
}

type author struct {
	Name string `xml:"name"`
}

type cdataStr struct {
	Value string `xml:",chardata"`
}

func (c *Client) fetchArticles(ctx context.Context, feedPath string, limit int) ([]Article, error) {
	rawURL := c.baseURL + feedPath
	var feed atomFeed
	if err := c.getXML(ctx, rawURL, &feed); err != nil {
		return nil, err
	}
	entries := feed.Entries
	if limit > 0 && limit < len(entries) {
		entries = entries[:limit]
	}
	out := make([]Article, 0, len(entries))
	for _, e := range entries {
		link := e.Link.Href
		if link == "" {
			link = e.ID
		}
		slug := slugFromURL(link)
		date := formatAtomDate(e.Published)
		names := make([]string, len(e.Authors))
		for i, a := range e.Authors {
			names[i] = a.Name
		}
		a := Article{
			Slug:    slug,
			Title:   stripTags(e.Title.Value),
			Date:    date,
			Authors: strings.Join(names, ", "),
			Excerpt: truncateStr(stripTags(e.Summary.Value), 200),
			URL:     link,
		}
		out = append(out, a)
	}
	return out, nil
}

// Latest returns the most recent research articles from the main Atom feed.
func (c *Client) Latest(ctx context.Context, limit int) ([]Article, error) {
	return c.fetchArticles(ctx, "/atom.xml", limit)
}

// Search searches articles by fetching the feed and filtering client-side.
// OWID does not expose a public JSON search API; we filter the full feed.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Article, error) {
	// Fetch all articles (feed has ~100+ entries in practice; we grab them all).
	articles, err := c.fetchArticles(ctx, "/atom.xml", 0)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(query)
	var out []Article
	for _, a := range articles {
		if strings.Contains(strings.ToLower(a.Title), q) ||
			strings.Contains(strings.ToLower(a.Excerpt), q) ||
			strings.Contains(strings.ToLower(a.Authors), q) {
			out = append(out, a)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

// ─── Grapher/chart API ───────────────────────────────────────────────────────

// chartMeta is the wire type for /<slug>.metadata.json.
type chartMeta struct {
	Chart struct {
		Title            string `json:"title"`
		OriginalChartURL string `json:"originalChartUrl"`
	} `json:"chart"`
	Columns map[string]columnMeta `json:"columns"`
}

type columnMeta struct {
	DescriptionShort string `json:"descriptionShort"`
	Unit             string `json:"unit"`
	Type             string `json:"type"`
}

// Chart fetches chart metadata for the given slug (e.g. "life-expectancy").
func (c *Client) Chart(ctx context.Context, slug string) (ChartRecord, error) {
	rawURL := c.baseURL + "/grapher/" + url.PathEscape(slug) + ".metadata.json"
	var meta chartMeta
	if err := c.getJSON(ctx, rawURL, &meta); err != nil {
		return ChartRecord{}, err
	}

	// Derive subtitle from first column's description.
	var subtitle string
	var chartType string
	for _, col := range meta.Columns {
		if col.DescriptionShort != "" {
			subtitle = truncateStr(col.DescriptionShort, 200)
		}
		if col.Type != "" {
			chartType = col.Type
		}
		break
	}
	chartURL := meta.Chart.OriginalChartURL
	if chartURL == "" {
		chartURL = c.baseURL + "/grapher/" + slug
	}

	return ChartRecord{
		Slug:     slug,
		Title:    meta.Chart.Title,
		Subtitle: subtitle,
		Type:     chartType,
		URL:      chartURL,
	}, nil
}

// ─── helpers ─────────────────────────────────────────────────────────────────

func slugFromURL(u string) string {
	parts := strings.Split(strings.TrimRight(u, "/"), "/")
	if len(parts) == 0 {
		return u
	}
	return parts[len(parts)-1]
}

func formatAtomDate(s string) string {
	// Atom dates: 2026-05-25T00:00:00.000Z or RFC3339 variants.
	for _, layout := range []string{
		"2006-01-02T15:04:05.999Z",
		time.RFC3339,
		"2006-01-02T15:04:05Z",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return s
}

func stripTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	out := b.String()
	out = strings.ReplaceAll(out, "&amp;", "&")
	out = strings.ReplaceAll(out, "&lt;", "<")
	out = strings.ReplaceAll(out, "&gt;", ">")
	out = strings.ReplaceAll(out, "&quot;", `"`)
	out = strings.ReplaceAll(out, "&#39;", "'")
	out = strings.ReplaceAll(out, "&apos;", "'")
	out = strings.TrimSpace(out)
	return out
}

func truncateStr(s string, n int) string {
	s = strings.TrimSpace(s)
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	return string(rs[:n-1]) + "..."
}
