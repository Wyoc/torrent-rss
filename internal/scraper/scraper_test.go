package scraper

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
