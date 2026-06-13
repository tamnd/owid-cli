package owid_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tamnd/owid-cli/owid"
)

func newTestClient(ts *httptest.Server) *owid.Client {
	cfg := owid.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return owid.NewClient(cfg)
}

const sampleAtomFeed = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
<title>Our World in Data</title>
<entry>
  <title><![CDATA[Climate change and food security]]></title>
  <id>https://ourworldindata.org/climate-food-security</id>
  <link rel="alternate" href="https://ourworldindata.org/climate-food-security"/>
  <published>2026-05-01T00:00:00.000Z</published>
  <author><name>Hannah Ritchie</name></author>
  <summary><![CDATA[How climate change is affecting food security worldwide.]]></summary>
</entry>
<entry>
  <title><![CDATA[Energy transition progress]]></title>
  <id>https://ourworldindata.org/energy-transition</id>
  <link rel="alternate" href="https://ourworldindata.org/energy-transition"/>
  <published>2026-04-15T00:00:00.000Z</published>
  <author><name>Pablo Rosado</name></author>
  <summary><![CDATA[Progress on the global energy transition from fossil fuels to renewables.]]></summary>
</entry>
</feed>`

func TestLatest(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/atom.xml" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(sampleAtomFeed))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	articles, err := c.Latest(context.Background(), 10)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if len(articles) != 2 {
		t.Fatalf("got %d articles, want 2", len(articles))
	}
	if articles[0].Title != "Climate change and food security" {
		t.Errorf("first title = %q", articles[0].Title)
	}
	if articles[0].Date != "2026-05-01" {
		t.Errorf("first date = %q", articles[0].Date)
	}
	if articles[0].Authors != "Hannah Ritchie" {
		t.Errorf("first authors = %q", articles[0].Authors)
	}
	if articles[0].URL == "" {
		t.Error("first URL is empty")
	}
}

func TestLatestLimit(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(sampleAtomFeed))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	articles, err := c.Latest(context.Background(), 1)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if len(articles) != 1 {
		t.Fatalf("got %d articles with limit=1, want 1", len(articles))
	}
}

func TestSearch(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(sampleAtomFeed))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	results, err := c.Search(context.Background(), "climate", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results for 'climate', want 1", len(results))
	}
	if !strings.Contains(strings.ToLower(results[0].Title), "climate") {
		t.Errorf("result title %q does not contain 'climate'", results[0].Title)
	}
}

func TestSearchNoResults(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(sampleAtomFeed))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	results, err := c.Search(context.Background(), "zzznomatch", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("got %d results for 'zzznomatch', want 0", len(results))
	}
}

const sampleChartMeta = `{
  "chart": {
    "title": "Life expectancy",
    "originalChartUrl": "https://ourworldindata.org/grapher/life-expectancy"
  },
  "columns": {
    "Period life expectancy at birth": {
      "descriptionShort": "How long the average person lives.",
      "unit": "years",
      "type": "Numeric"
    }
  }
}`

func TestChart(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/grapher/life-expectancy.metadata.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(sampleChartMeta))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	chart, err := c.Chart(context.Background(), "life-expectancy")
	if err != nil {
		t.Fatalf("Chart: %v", err)
	}
	if chart.Slug != "life-expectancy" {
		t.Errorf("slug = %q", chart.Slug)
	}
	if chart.Title != "Life expectancy" {
		t.Errorf("title = %q", chart.Title)
	}
	if chart.URL == "" {
		t.Error("URL is empty")
	}
}

func TestChartNotFound(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	_, err := c.Chart(context.Background(), "no-such-chart")
	if err == nil {
		t.Fatal("expected error for missing chart, got nil")
	}
}

func TestUserAgent(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua := r.Header.Get("User-Agent")
		if ua == "" {
			t.Error("request carried no User-Agent")
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(sampleAtomFeed))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	_, err := c.Latest(context.Background(), 1)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
}
