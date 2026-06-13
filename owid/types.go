package owid

// Article is the record emitted for research articles and data insights.
type Article struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Date    string `json:"date"`
	Authors string `json:"authors"`
	Excerpt string `json:"excerpt"`
	URL     string `json:"url"`
}

// ChartRecord is the record emitted for a grapher chart.
type ChartRecord struct {
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Type     string `json:"type"`
	URL      string `json:"url"`
}
