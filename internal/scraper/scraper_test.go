package scraper

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/models"
)

// Mock HTML for testing parser functionality
const mockTorrentHTML = `
<!DOCTYPE html>
<html>
<head>
    <title>Torrent Site</title>
</head>
<body>
    <table class="torrent-list">
        <thead>
            <tr>
                <th>Name</th>
                <th>Links</th>
            </tr>
        </thead>
        <tbody>
            <tr class="torrent-row">
                <td class="name">
                    <a href="/torrent/12345" class="title-link">Ubuntu 22.04 LTS ISO</a>
                </td>
                <td class="links">
                    <a href="magnet:?xt=urn:btih:abc123" class="magnet-link">Magnet</a>
                </td>
            </tr>
            <tr class="torrent-row">
                <td class="name">
                    <a href="/torrent/67890" class="title-link">Debian 12 ISO</a>
                </td>
                <td class="links">
                    <a href="magnet:?xt=urn:btih:def456" class="magnet-link">Magnet</a>
                </td>
            </tr>
            <tr class="torrent-row">
                <td class="name">
                    <a href="/torrent/11111" class="title-link">Fedora 39 Workstation</a>
                </td>
                <td class="links">
                    <a href="magnet:?xt=urn:btih:ghi789" class="magnet-link">Magnet</a>
                </td>
            </tr>
        </tbody>
    </table>
</body>
</html>
`

// TestParseHTML tests the basic HTML parsing functionality
func TestParseHTML(t *testing.T) {
	parser := NewParser()

	t.Run("ParseValidHTML", func(t *testing.T) {
		reader := strings.NewReader(mockTorrentHTML)
		doc, err := parser.ParseHTML(reader, "")
		if err != nil {
			t.Fatalf("Expected no error, got: %v", err)
		}
		if doc == nil {
			t.Fatal("Expected document, got nil")
		}
	})

	t.Run("ParseWithSelector", func(t *testing.T) {
		reader := strings.NewReader(mockTorrentHTML)
		doc, err := parser.ParseHTML(reader, "table.torrent-list")
		if err != nil {
			t.Fatalf("Expected no error, got: %v", err)
		}
		if doc == nil {
			t.Fatal("Expected document, got nil")
		}
	})

	t.Run("ParseNilReader", func(t *testing.T) {
		_, err := parser.ParseHTML(nil, "")
		if err == nil {
			t.Fatal("Expected error for nil reader, got nil")
		}
	})

	t.Run("ParseInvalidHTML", func(t *testing.T) {
		// goquery is forgiving and can parse even malformed HTML
		reader := strings.NewReader("<html><body><div>Unclosed div</body></html>")
		doc, err := parser.ParseHTML(reader, "")
		if err != nil {
			t.Fatalf("Expected no error for malformed HTML, got: %v", err)
		}
		if doc == nil {
			t.Fatal("Expected document, got nil")
		}
	})
}

// TestExtractText tests text extraction from HTML elements
func TestExtractText(t *testing.T) {
	parser := NewParser()
	reader := strings.NewReader(mockTorrentHTML)
	doc, err := parser.ParseHTML(reader, "")
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	t.Run("ExtractSingleText", func(t *testing.T) {
		// Get the first torrent row
		firstRow := doc.Find("tr.torrent-row").First()
		text := parser.ExtractText(firstRow, "td.name a")
		expected := "Ubuntu 22.04 LTS ISO"
		if text != expected {
			t.Errorf("Expected '%s', got '%s'", expected, text)
		}
	})

	t.Run("ExtractFromNestedSelector", func(t *testing.T) {
		selection := doc.Find("table.torrent-list tbody")
		text := parser.ExtractText(selection, "tr:first-child td.name a")
		expected := "Ubuntu 22.04 LTS ISO"
		if text != expected {
			t.Errorf("Expected '%s', got '%s'", expected, text)
		}
	})

	t.Run("ExtractNonExistentSelector", func(t *testing.T) {
		selection := doc.Find("table.torrent-list")
		text := parser.ExtractText(selection, "div.nonexistent")
		if text != "" {
			t.Errorf("Expected empty string, got '%s'", text)
		}
	})

	t.Run("ExtractWithNilSelection", func(t *testing.T) {
		text := parser.ExtractText(nil, "a")
		if text != "" {
			t.Errorf("Expected empty string for nil selection, got '%s'", text)
		}
	})
}

// TestExtractAttr tests attribute extraction from HTML elements
func TestExtractAttr(t *testing.T) {
	parser := NewParser()
	reader := strings.NewReader(mockTorrentHTML)
	doc, err := parser.ParseHTML(reader, "")
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	t.Run("ExtractHrefAttribute", func(t *testing.T) {
		firstRow := doc.Find("tr.torrent-row").First()
		href := parser.ExtractAttr(firstRow, "td.name a", "href")
		expected := "/torrent/12345"
		if href != expected {
			t.Errorf("Expected '%s', got '%s'", expected, href)
		}
	})

	t.Run("ExtractMagnetLink", func(t *testing.T) {
		firstRow := doc.Find("tr.torrent-row").First()
		magnet := parser.ExtractAttr(firstRow, "a.magnet-link", "href")
		if !strings.HasPrefix(magnet, "magnet:") {
			t.Errorf("Expected magnet link, got '%s'", magnet)
		}
		expected := "magnet:?xt=urn:btih:abc123"
		if magnet != expected {
			t.Errorf("Expected '%s', got '%s'", expected, magnet)
		}
	})

	t.Run("ExtractNonExistentAttribute", func(t *testing.T) {
		firstRow := doc.Find("tr.torrent-row").First()
		attr := parser.ExtractAttr(firstRow, "td.name a", "data-nonexistent")
		if attr != "" {
			t.Errorf("Expected empty string, got '%s'", attr)
		}
	})

	t.Run("ExtractWithNilSelection", func(t *testing.T) {
		attr := parser.ExtractAttr(nil, "a", "href")
		if attr != "" {
			t.Errorf("Expected empty string for nil selection, got '%s'", attr)
		}
	})

	t.Run("ExtractWithEmptyAttr", func(t *testing.T) {
		firstRow := doc.Find("tr.torrent-row").First()
		attr := parser.ExtractAttr(firstRow, "td.name a", "")
		if attr != "" {
			t.Errorf("Expected empty string for empty attr name, got '%s'", attr)
		}
	})
}

// TestExtractAllText tests extracting text from multiple elements
func TestExtractAllText(t *testing.T) {
	parser := NewParser()
	reader := strings.NewReader(mockTorrentHTML)
	doc, err := parser.ParseHTML(reader, "")
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	t.Run("ExtractAllTitles", func(t *testing.T) {
		titles := parser.ExtractAllText(doc.Selection, "tr.torrent-row td.name a")
		expected := []string{
			"Ubuntu 22.04 LTS ISO",
			"Debian 12 ISO",
			"Fedora 39 Workstation",
		}
		if len(titles) != len(expected) {
			t.Fatalf("Expected %d titles, got %d", len(expected), len(titles))
		}
		for i, title := range titles {
			if title != expected[i] {
				t.Errorf("Title %d: expected '%s', got '%s'", i, expected[i], title)
			}
		}
	})

	t.Run("ExtractAllWithNilSelection", func(t *testing.T) {
		results := parser.ExtractAllText(nil, "a")
		if len(results) != 0 {
			t.Errorf("Expected empty slice for nil selection, got %d items", len(results))
		}
	})
}

// TestExtractAllAttr tests extracting attributes from multiple elements
func TestExtractAllAttr(t *testing.T) {
	parser := NewParser()
	reader := strings.NewReader(mockTorrentHTML)
	doc, err := parser.ParseHTML(reader, "")
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	t.Run("ExtractAllHrefs", func(t *testing.T) {
		hrefs := parser.ExtractAllAttr(doc.Selection, "tr.torrent-row td.name a", "href")
		expected := []string{
			"/torrent/12345",
			"/torrent/67890",
			"/torrent/11111",
		}
		if len(hrefs) != len(expected) {
			t.Fatalf("Expected %d hrefs, got %d", len(expected), len(hrefs))
		}
		for i, href := range hrefs {
			if href != expected[i] {
				t.Errorf("Href %d: expected '%s', got '%s'", i, expected[i], href)
			}
		}
	})

	t.Run("ExtractAllMagnets", func(t *testing.T) {
		magnets := parser.ExtractAllAttr(doc.Selection, "a.magnet-link", "href")
		if len(magnets) != 3 {
			t.Fatalf("Expected 3 magnet links, got %d", len(magnets))
		}
		for i, magnet := range magnets {
			if !strings.HasPrefix(magnet, "magnet:") {
				t.Errorf("Magnet %d: expected magnet link, got '%s'", i, magnet)
			}
		}
	})

	t.Run("ExtractAllWithNilSelection", func(t *testing.T) {
		results := parser.ExtractAllAttr(nil, "a", "href")
		if len(results) != 0 {
			t.Errorf("Expected empty slice for nil selection, got %d items", len(results))
		}
	})
}

// TestValidateSelector tests CSS selector validation
func TestValidateSelector(t *testing.T) {
	parser := NewParser()

	t.Run("ValidSelector", func(t *testing.T) {
		err := parser.ValidateSelector("table.torrent-list tr td.name a")
		if err != nil {
			t.Errorf("Expected valid selector to pass, got error: %v", err)
		}
	})

	t.Run("EmptySelector", func(t *testing.T) {
		err := parser.ValidateSelector("")
		if err == nil {
			t.Error("Expected error for empty selector, got nil")
		}
	})

	t.Run("ComplexSelector", func(t *testing.T) {
		err := parser.ValidateSelector("div > p:nth-child(2) a[href^='http']")
		if err != nil {
			t.Errorf("Expected valid complex selector to pass, got error: %v", err)
		}
	})
}

// TestHTTPClient tests the HTTP client functionality
func TestHTTPClient(t *testing.T) {
	t.Run("SuccessfulFetch", func(t *testing.T) {
		// Create a test server that returns mock HTML
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Verify User-Agent header
			userAgent := r.Header.Get("User-Agent")
			if userAgent == "" {
				t.Error("Expected User-Agent header to be set")
			}

			w.WriteHeader(http.StatusOK)
			w.Write([]byte(mockTorrentHTML))
		}))
		defer server.Close()

		client := NewHTTPClient(&HTTPClientConfig{
			Timeout:    5 * time.Second,
			UserAgent:  "TestBot/1.0",
			MaxRetries: 3,
			BaseDelay:  100 * time.Millisecond,
		})

		ctx := context.Background()
		resp, err := client.Fetch(ctx, server.URL)
		if err != nil {
			t.Fatalf("Expected successful fetch, got error: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status 200, got %d", resp.StatusCode)
		}
	})

	t.Run("FetchWith404Error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte("Not Found"))
		}))
		defer server.Close()

		client := NewHTTPClient(nil) // Use default config
		ctx := context.Background()
		resp, err := client.Fetch(ctx, server.URL)
		if err == nil {
			resp.Body.Close()
			t.Fatal("Expected error for 404, got nil")
		}
		if !strings.Contains(err.Error(), "404") {
			t.Errorf("Expected error to mention 404, got: %v", err)
		}
	})

	t.Run("FetchWithRetry", func(t *testing.T) {
		attemptCount := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attemptCount++
			if attemptCount < 3 {
				// Fail first 2 attempts
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte("Server Error"))
			} else {
				// Succeed on 3rd attempt
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("Success"))
			}
		}))
		defer server.Close()

		client := NewHTTPClient(&HTTPClientConfig{
			Timeout:    5 * time.Second,
			UserAgent:  "TestBot/1.0",
			MaxRetries: 3,
			BaseDelay:  50 * time.Millisecond,
		})

		ctx := context.Background()
		resp, err := client.Fetch(ctx, server.URL)
		if err != nil {
			t.Fatalf("Expected successful fetch after retries, got error: %v", err)
		}
		defer resp.Body.Close()

		if attemptCount != 3 {
			t.Errorf("Expected 3 attempts, got %d", attemptCount)
		}
	})

	t.Run("FetchWithContextCancellation", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(2 * time.Second) // Simulate slow response
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		client := NewHTTPClient(&HTTPClientConfig{
			Timeout:    10 * time.Second,
			UserAgent:  "TestBot/1.0",
			MaxRetries: 3,
			BaseDelay:  100 * time.Millisecond,
		})

		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()

		_, err := client.Fetch(ctx, server.URL)
		if err == nil {
			t.Fatal("Expected error for context cancellation, got nil")
		}
	})

	t.Run("FetchWithInvalidURL", func(t *testing.T) {
		client := NewHTTPClient(nil)
		ctx := context.Background()
		_, err := client.Fetch(ctx, "://invalid-url")
		if err == nil {
			t.Fatal("Expected error for invalid URL, got nil")
		}
	})
}

// TestIntegration tests the full workflow of fetching and parsing HTML
func TestIntegration(t *testing.T) {
	// Create a test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(mockTorrentHTML))
	}))
	defer server.Close()

	// Create HTTP client
	client := NewHTTPClient(&HTTPClientConfig{
		Timeout:    5 * time.Second,
		UserAgent:  "TestBot/1.0",
		MaxRetries: 3,
		BaseDelay:  100 * time.Millisecond,
	})

	// Fetch HTML
	ctx := context.Background()
	resp, err := client.Fetch(ctx, server.URL)
	if err != nil {
		t.Fatalf("Failed to fetch HTML: %v", err)
	}
	defer resp.Body.Close()

	// Parse HTML
	parser := NewParser()
	doc, err := parser.ParseHTML(resp.Body, "")
	if err != nil {
		t.Fatalf("Failed to parse HTML: %v", err)
	}

	// Extract data using CSS selectors
	titles := parser.ExtractAllText(doc.Selection, "tr.torrent-row td.name a")
	if len(titles) != 3 {
		t.Fatalf("Expected 3 titles, got %d", len(titles))
	}

	hrefs := parser.ExtractAllAttr(doc.Selection, "tr.torrent-row td.name a", "href")
	if len(hrefs) != 3 {
		t.Fatalf("Expected 3 hrefs, got %d", len(hrefs))
	}

	magnets := parser.ExtractAllAttr(doc.Selection, "a.magnet-link", "href")
	if len(magnets) != 3 {
		t.Fatalf("Expected 3 magnet links, got %d", len(magnets))
	}

	// Verify extracted data
	expectedTitle := "Ubuntu 22.04 LTS ISO"
	if titles[0] != expectedTitle {
		t.Errorf("Expected first title '%s', got '%s'", expectedTitle, titles[0])
	}

	expectedHref := "/torrent/12345"
	if hrefs[0] != expectedHref {
		t.Errorf("Expected first href '%s', got '%s'", expectedHref, hrefs[0])
	}

	if !strings.HasPrefix(magnets[0], "magnet:") {
		t.Errorf("Expected magnet link, got '%s'", magnets[0])
	}

	t.Logf("Successfully parsed %d torrents", len(titles))
	for i := range titles {
		t.Logf("  - %s (%s) -> %s", titles[i], hrefs[i], magnets[i])
	}
}

// BenchmarkParser benchmarks the parser performance
func BenchmarkParser(b *testing.B) {
	parser := NewParser()
	reader := strings.NewReader(mockTorrentHTML)
	doc, _ := parser.ParseHTML(reader, "")

	b.Run("ExtractText", func(b *testing.B) {
		firstRow := doc.Find("tr.torrent-row").First()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			parser.ExtractText(firstRow, "td.name a")
		}
	})

	b.Run("ExtractAttr", func(b *testing.B) {
		firstRow := doc.Find("tr.torrent-row").First()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			parser.ExtractAttr(firstRow, "td.name a", "href")
		}
	})

	b.Run("ExtractAllText", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			parser.ExtractAllText(doc.Selection, "tr.torrent-row td.name a")
		}
	})
}

// Example demonstrates how to use the parser with real-world HTML
func ExampleParser() {
	parser := NewParser()

	// Parse HTML
	html := strings.NewReader(mockTorrentHTML)
	doc, err := parser.ParseHTML(html, "")
	if err != nil {
		fmt.Printf("Error parsing HTML: %v\n", err)
		return
	}

	// Extract all torrent titles
	titles := parser.ExtractAllText(doc.Selection, "tr.torrent-row td.name a")

	// Extract magnet links
	magnets := parser.ExtractAllAttr(doc.Selection, "a.magnet-link", "href")

	// Display results
	fmt.Printf("Found %d torrents:\n", len(titles))
	for i, title := range titles {
		fmt.Printf("  %d. %s\n", i+1, title)
		if i < len(magnets) {
			fmt.Printf("     Magnet: %s\n", magnets[i])
		}
	}
}

// ==================== SCRAPER TESTS ====================

// Mock HTML with more detailed torrent information
const detailedTorrentHTML = `
<!DOCTYPE html>
<html>
<body>
    <table class="torrent-list">
        <tbody>
            <tr class="torrent-row">
                <td class="name">
                    <a href="/torrent/12345" class="title-link">Ubuntu 22.04 LTS ISO</a>
                </td>
                <td class="links">
                    <a href="magnet:?xt=urn:btih:abc123def456" class="magnet-link">Magnet</a>
                </td>
                <td class="date">2024-01-15 10:30:00</td>
                <td class="size">3.5 GB</td>
                <td class="seeders">150</td>
                <td class="leechers">25</td>
            </tr>
            <tr class="torrent-row">
                <td class="name">
                    <a href="/torrent/67890" class="title-link">Windows 11 ISO</a>
                </td>
                <td class="links">
                    <a href="magnet:?xt=urn:btih:ghi789jkl012" class="magnet-link">Magnet</a>
                </td>
                <td class="date">2024-01-14 15:45:00</td>
                <td class="size">5.2 GB</td>
                <td class="seeders">200</td>
                <td class="leechers">50</td>
            </tr>
            <tr class="torrent-row">
                <td class="name">
                    <a href="/torrent/11111" class="title-link">MacOS Ventura</a>
                </td>
                <td class="links">
                    <a href="magnet:?xt=urn:btih:mno345pqr678" class="magnet-link">Magnet</a>
                </td>
                <td class="date">2024-01-13 09:15:00</td>
                <td class="size">12.8 GB</td>
                <td class="seeders">75</td>
                <td class="leechers">10</td>
            </tr>
            <tr class="torrent-row">
                <td class="name">
                    <a href="/torrent/22222" class="title-link">Debian 12 Server Edition</a>
                </td>
                <td class="links">
                    <a href="magnet:?xt=urn:btih:stu901vwx234" class="magnet-link">Magnet</a>
                </td>
                <td class="date">2024-01-12 20:00:00</td>
                <td class="size">700 MB</td>
                <td class="seeders">100</td>
                <td class="leechers">15</td>
            </tr>
        </tbody>
    </table>
</body>
</html>
`

// createTestSiteConfig creates a site config for testing
func createTestSiteConfig(url string, patterns []string) config.SiteConfig {
	cfg := config.SiteConfig{
		Name:             "TestSite",
		URL:              url,
		Enabled:          true,
		Patterns:         patterns,
		Selector:         "tr.torrent-row",
		TitleSelector:    "td.name a",
		LinkSelector:     "td.name a",
		MagnetSelector:   "a.magnet-link",
		DateSelector:     "td.date",
		SizeSelector:     "td.size",
		SeedersSelector:  "td.seeders",
		LeechersSelector: "td.leechers",
	}

	// Compile patterns
	cfg.CompiledPatterns = make([]*regexp.Regexp, 0, len(patterns))
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		cfg.CompiledPatterns = append(cfg.CompiledPatterns, re)
	}

	return cfg
}

// TestScraperNew tests the scraper constructor
func TestScraperNew(t *testing.T) {
	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     100,
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel) // Quiet for tests

	scraper := New(cfg, logger)
	if scraper == nil {
		t.Fatal("Expected scraper to be created, got nil")
	}
	if scraper.httpClient == nil {
		t.Error("Expected httpClient to be initialized")
	}
	if scraper.parser == nil {
		t.Error("Expected parser to be initialized")
	}
	if scraper.logger == nil {
		t.Error("Expected logger to be initialized")
	}
	if scraper.config == nil {
		t.Error("Expected config to be set")
	}
}

// TestScraperNewWithNilLogger tests that scraper handles nil logger
func TestScraperNewWithNilLogger(t *testing.T) {
	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     100,
	}

	scraper := New(cfg, nil)
	if scraper == nil {
		t.Fatal("Expected scraper to be created, got nil")
	}
	if scraper.logger == nil {
		t.Error("Expected logger to be initialized even when nil passed")
	}
}

// TestScraperScrapeSuccess tests successful scraping
func TestScraperScrapeSuccess(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(detailedTorrentHTML))
	}))
	defer server.Close()

	// Create scraper
	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     100,
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)
	scraper := New(cfg, logger)

	// Create site config with no pattern filters (match all)
	siteConfig := createTestSiteConfig(server.URL, []string{"(?i).*"})

	// Scrape
	ctx := context.Background()
	items, err := scraper.Scrape(ctx, siteConfig)
	if err != nil {
		t.Fatalf("Expected successful scrape, got error: %v", err)
	}

	// Verify results
	if len(items) != 4 {
		t.Fatalf("Expected 4 items, got %d", len(items))
	}

	// Check first item
	first := items[0]
	if first.Title != "Ubuntu 22.04 LTS ISO" {
		t.Errorf("Expected title 'Ubuntu 22.04 LTS ISO', got '%s'", first.Title)
	}
	if !strings.Contains(first.Link, "/torrent/12345") {
		t.Errorf("Expected link to contain '/torrent/12345', got '%s'", first.Link)
	}
	if !strings.HasPrefix(first.MagnetURL, "magnet:") {
		t.Errorf("Expected magnet URL, got '%s'", first.MagnetURL)
	}
	if first.Site != "TestSite" {
		t.Errorf("Expected site 'TestSite', got '%s'", first.Site)
	}
	if first.Size != "3.5 GB" {
		t.Errorf("Expected size '3.5 GB', got '%s'", first.Size)
	}
	if first.Seeders != 150 {
		t.Errorf("Expected 150 seeders, got %d", first.Seeders)
	}
	if first.Leechers != 25 {
		t.Errorf("Expected 25 leechers, got %d", first.Leechers)
	}
	if first.GUID == "" {
		t.Error("Expected GUID to be set")
	}
}

// TestScraperPatternMatching tests pattern filtering
func TestScraperPatternMatching(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(detailedTorrentHTML))
	}))
	defer server.Close()

	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     100,
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)
	scraper := New(cfg, logger)

	t.Run("MatchSinglePattern", func(t *testing.T) {
		// Only match Ubuntu
		siteConfig := createTestSiteConfig(server.URL, []string{"(?i)ubuntu"})
		ctx := context.Background()
		items, err := scraper.Scrape(ctx, siteConfig)
		if err != nil {
			t.Fatalf("Expected successful scrape, got error: %v", err)
		}
		if len(items) != 1 {
			t.Fatalf("Expected 1 item matching 'ubuntu', got %d", len(items))
		}
		if !strings.Contains(strings.ToLower(items[0].Title), "ubuntu") {
			t.Errorf("Expected Ubuntu in title, got '%s'", items[0].Title)
		}
	})

	t.Run("MatchMultiplePatterns", func(t *testing.T) {
		// Match Ubuntu OR Windows
		siteConfig := createTestSiteConfig(server.URL, []string{"(?i)ubuntu", "(?i)windows"})
		ctx := context.Background()
		items, err := scraper.Scrape(ctx, siteConfig)
		if err != nil {
			t.Fatalf("Expected successful scrape, got error: %v", err)
		}
		if len(items) != 2 {
			t.Fatalf("Expected 2 items matching patterns, got %d", len(items))
		}
	})

	t.Run("NoMatches", func(t *testing.T) {
		// Match something that doesn't exist
		siteConfig := createTestSiteConfig(server.URL, []string{"(?i)nonexistent"})
		ctx := context.Background()
		items, err := scraper.Scrape(ctx, siteConfig)
		if err != nil {
			t.Fatalf("Expected successful scrape with no matches, got error: %v", err)
		}
		if len(items) != 0 {
			t.Fatalf("Expected 0 items matching 'nonexistent', got %d", len(items))
		}
	})

	t.Run("ComplexPattern", func(t *testing.T) {
		// Match items with numbers in the title
		siteConfig := createTestSiteConfig(server.URL, []string{"(?i)\\d+"})
		ctx := context.Background()
		items, err := scraper.Scrape(ctx, siteConfig)
		if err != nil {
			t.Fatalf("Expected successful scrape, got error: %v", err)
		}
		// Ubuntu 22.04, Windows 11, Debian 12 should match
		if len(items) != 3 {
			t.Fatalf("Expected 3 items with numbers, got %d", len(items))
		}
	})
}

// TestScraperMissingOptionalFields tests handling of missing optional fields
func TestScraperMissingOptionalFields(t *testing.T) {
	minimalHTML := `
	<html>
	<body>
		<table>
			<tr class="torrent-row">
				<td class="name">
					<a href="/torrent/1">Test Torrent</a>
				</td>
			</tr>
		</table>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(minimalHTML))
	}))
	defer server.Close()

	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     100,
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)
	scraper := New(cfg, logger)

	// Config without optional selectors
	siteConfig := config.SiteConfig{
		Name:          "TestSite",
		URL:           server.URL,
		Enabled:       true,
		Patterns:      []string{"(?i).*"},
		Selector:      "tr.torrent-row",
		TitleSelector: "td.name a",
		LinkSelector:  "td.name a",
		// No magnet, date, size, seeders, leechers
	}
	siteConfig.CompiledPatterns = []*regexp.Regexp{regexp.MustCompile("(?i).*")}

	ctx := context.Background()
	items, err := scraper.Scrape(ctx, siteConfig)
	if err != nil {
		t.Fatalf("Expected successful scrape, got error: %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("Expected 1 item, got %d", len(items))
	}

	item := items[0]
	if item.Title != "Test Torrent" {
		t.Errorf("Expected title 'Test Torrent', got '%s'", item.Title)
	}
	if item.MagnetURL != "" {
		t.Errorf("Expected empty magnet URL, got '%s'", item.MagnetURL)
	}
	if item.Size != "" {
		t.Errorf("Expected empty size, got '%s'", item.Size)
	}
	if item.Seeders != 0 {
		t.Errorf("Expected 0 seeders, got %d", item.Seeders)
	}
	if item.Leechers != 0 {
		t.Errorf("Expected 0 leechers, got %d", item.Leechers)
	}
}

// TestScraperInvalidSelectors tests handling of invalid selectors
func TestScraperInvalidSelectors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(detailedTorrentHTML))
	}))
	defer server.Close()

	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     100,
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)
	scraper := New(cfg, logger)

	t.Run("InvalidMainSelector", func(t *testing.T) {
		siteConfig := createTestSiteConfig(server.URL, []string{"(?i).*"})
		siteConfig.Selector = "tr.nonexistent"

		ctx := context.Background()
		items, err := scraper.Scrape(ctx, siteConfig)
		if err != nil {
			t.Fatalf("Expected no error, got: %v", err)
		}
		if len(items) != 0 {
			t.Errorf("Expected 0 items for invalid selector, got %d", len(items))
		}
	})

	t.Run("InvalidTitleSelector", func(t *testing.T) {
		siteConfig := createTestSiteConfig(server.URL, []string{"(?i).*"})
		siteConfig.TitleSelector = "td.nonexistent"

		ctx := context.Background()
		items, err := scraper.Scrape(ctx, siteConfig)
		// Should complete but get no items since title is required
		if err == nil {
			t.Error("Expected error for missing titles")
		}
		if len(items) != 0 {
			t.Errorf("Expected 0 items when titles can't be extracted, got %d", len(items))
		}
	})
}

// TestScraperContextCancellation tests context cancellation
func TestScraperContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(detailedTorrentHTML))
	}))
	defer server.Close()

	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     100,
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)
	scraper := New(cfg, logger)

	siteConfig := createTestSiteConfig(server.URL, []string{"(?i).*"})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := scraper.Scrape(ctx, siteConfig)
	if err == nil {
		t.Fatal("Expected error for context cancellation, got nil")
	}
	if !strings.Contains(err.Error(), "context") && !strings.Contains(err.Error(), "timeout") {
		t.Errorf("Expected context/timeout error, got: %v", err)
	}
}

// TestScraperMaxResults tests max results limiting
func TestScraperMaxResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(detailedTorrentHTML))
	}))
	defer server.Close()

	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     2, // Limit to 2 results
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)
	scraper := New(cfg, logger)

	siteConfig := createTestSiteConfig(server.URL, []string{"(?i).*"})

	ctx := context.Background()
	items, err := scraper.Scrape(ctx, siteConfig)
	if err != nil {
		t.Fatalf("Expected successful scrape, got error: %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("Expected 2 items (limited by MaxResults), got %d", len(items))
	}
}

// TestScraperGUIDGeneration tests GUID generation
func TestScraperGUIDGeneration(t *testing.T) {
	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     100,
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)
	scraper := New(cfg, logger)

	t.Run("GUIDFromMagnet", func(t *testing.T) {
		magnetURL := "magnet:?xt=urn:btih:abc123def456&dn=test"
		link := "http://example.com/torrent/1"
		guid := scraper.generateGUID(magnetURL, link)

		if guid != "abc123def456" {
			t.Errorf("Expected GUID 'abc123def456', got '%s'", guid)
		}
	})

	t.Run("GUIDFromLink", func(t *testing.T) {
		magnetURL := ""
		link := "http://example.com/torrent/1"
		guid := scraper.generateGUID(magnetURL, link)

		if guid == "" {
			t.Error("Expected non-empty GUID from link")
		}
		// Should be a valid hex string (SHA256 = 64 chars)
		if len(guid) != 64 {
			t.Errorf("Expected 64-char hex string, got %d chars: %s", len(guid), guid)
		}
	})

	t.Run("ConsistentGUID", func(t *testing.T) {
		link := "http://example.com/torrent/1"
		guid1 := scraper.generateGUID("", link)
		guid2 := scraper.generateGUID("", link)

		if guid1 != guid2 {
			t.Error("Expected consistent GUIDs for same link")
		}
	})
}

// TestExtractInfoHash tests info hash extraction from magnet URLs
func TestExtractInfoHash(t *testing.T) {
	scraper := &Scraper{}

	tests := []struct {
		name      string
		magnetURL string
		expected  string
	}{
		{
			name:      "StandardMagnet",
			magnetURL: "magnet:?xt=urn:btih:ABC123DEF456&dn=test",
			expected:  "abc123def456",
		},
		{
			name:      "MagnetWithMultipleParams",
			magnetURL: "magnet:?xt=urn:btih:1234567890ABCDEF&tr=http://tracker.com&dn=file",
			expected:  "1234567890abcdef",
		},
		{
			name:      "MagnetWithoutParams",
			magnetURL: "magnet:?xt=urn:btih:FEDCBA0987654321",
			expected:  "fedcba0987654321",
		},
		{
			name:      "InvalidMagnet",
			magnetURL: "http://example.com/not-a-magnet",
			expected:  "",
		},
		{
			name:      "MagnetWithoutHash",
			magnetURL: "magnet:?dn=test",
			expected:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := scraper.extractInfoHash(tt.magnetURL)
			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

// TestMakeAbsoluteURL tests URL absolutization
func TestMakeAbsoluteURL(t *testing.T) {
	scraper := &Scraper{}

	tests := []struct {
		name     string
		link     string
		baseURL  string
		expected string
	}{
		{
			name:     "AlreadyAbsolute",
			link:     "http://example.com/torrent/1",
			baseURL:  "http://site.com",
			expected: "http://example.com/torrent/1",
		},
		{
			name:     "RootRelative",
			link:     "/torrent/1",
			baseURL:  "http://example.com/page",
			expected: "http://example.com/torrent/1",
		},
		{
			name:     "ProtocolRelative",
			link:     "//cdn.example.com/file",
			baseURL:  "https://example.com",
			expected: "https://cdn.example.com/file",
		},
		{
			name:     "HTTPSBase",
			link:     "/torrent/1",
			baseURL:  "https://example.com/search",
			expected: "https://example.com/torrent/1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := scraper.makeAbsoluteURL(tt.link, tt.baseURL)
			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

// TestParseInt tests integer parsing with formatting
func TestParseInt(t *testing.T) {
	scraper := &Scraper{}

	tests := []struct {
		name     string
		input    string
		expected int
		wantErr  bool
	}{
		{"SimpleNumber", "123", 123, false},
		{"WithCommas", "1,234", 1234, false},
		{"WithSpaces", "1 234", 1234, false},
		{"Mixed", "1,234.56", 123456, false},
		{"NoDigits", "abc", 0, true},
		{"Empty", "", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := scraper.parseInt(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Error("Expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("Expected no error, got: %v", err)
				}
				if result != tt.expected {
					t.Errorf("Expected %d, got %d", tt.expected, result)
				}
			}
		})
	}
}

// TestScraperImplementsInterface tests that Scraper implements models.Scraper
func TestScraperImplementsInterface(t *testing.T) {
	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     100,
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	var _ models.Scraper = New(cfg, logger)
}

// TestScraperHTTPError tests handling of HTTP errors
func TestScraperHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("Internal Server Error"))
	}))
	defer server.Close()

	cfg := &config.ScrapingConfig{
		TimeoutSeconds: 10,
		UserAgent:      "TestAgent/1.0",
		MaxResults:     100,
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)
	scraper := New(cfg, logger)

	siteConfig := createTestSiteConfig(server.URL, []string{"(?i).*"})

	ctx := context.Background()
	_, err := scraper.Scrape(ctx, siteConfig)
	if err == nil {
		t.Fatal("Expected error for HTTP 500, got nil")
	}
}
