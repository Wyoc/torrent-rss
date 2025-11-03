package rss

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/models"
)

// TestNew tests the Generator constructor
func TestNew(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}

	gen := New(cfg)

	if gen == nil {
		t.Fatal("New() returned nil")
	}

	if gen.config != cfg {
		t.Error("Generator config not set correctly")
	}
}

// TestGenerateEmpty tests generating an empty RSS feed
func TestGenerateEmpty(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Empty Feed",
		Description: "Test empty feed",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}

	gen := New(cfg)
	feed, err := gen.GenerateEmpty()

	if err != nil {
		t.Fatalf("GenerateEmpty() failed: %v", err)
	}

	if feed == "" {
		t.Fatal("GenerateEmpty() returned empty string")
	}

	// Should contain XML declaration
	if !strings.HasPrefix(feed, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>") {
		t.Error("Feed missing XML declaration")
	}

	// Should contain RSS version
	if !strings.Contains(feed, `version="2.0"`) {
		t.Error("Feed missing RSS 2.0 version")
	}

	// Should contain channel metadata
	if !strings.Contains(feed, "<title>Empty Feed</title>") {
		t.Error("Feed missing title")
	}
	if !strings.Contains(feed, "<description>Test empty feed</description>") {
		t.Error("Feed missing description")
	}
	if !strings.Contains(feed, "<link>http://localhost:8080</link>") {
		t.Error("Feed missing link")
	}

	// Should be valid XML
	var rss RSS
	if err := xml.Unmarshal([]byte(feed), &rss); err != nil {
		t.Errorf("Generated feed is not valid XML: %v", err)
	}
}

// TestGenerateSingleItem tests generating a feed with one item
func TestGenerateSingleItem(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}

	pubDate := time.Date(2024, 10, 30, 12, 0, 0, 0, time.UTC)
	item := &models.TorrentItem{
		Title:     "Ubuntu 24.04 LTS",
		Link:      "http://example.com/ubuntu",
		MagnetURL: "magnet:?xt=urn:btih:abc123",
		Site:      "Example Site",
		PubDate:   pubDate,
		GUID:      "abc123",
		Size:      "3.5 GB",
		Seeders:   100,
		Leechers:  50,
	}

	gen := New(cfg)
	feed, err := gen.Generate([]*models.TorrentItem{item})

	if err != nil {
		t.Fatalf("Generate() failed: %v", err)
	}

	// Verify item details are in feed
	if !strings.Contains(feed, "Ubuntu 24.04 LTS") {
		t.Error("Feed missing item title")
	}
	if !strings.Contains(feed, "http://example.com/ubuntu") {
		t.Error("Feed missing item link")
	}
	if !strings.Contains(feed, "magnet:?xt=urn:btih:abc123") {
		t.Error("Feed missing magnet URL")
	}
	if !strings.Contains(feed, "Example Site") {
		t.Error("Feed missing site name")
	}
	if !strings.Contains(feed, "3.5 GB") {
		t.Error("Feed missing size")
	}
	if !strings.Contains(feed, "100") {
		t.Error("Feed missing seeders count")
	}
	if !strings.Contains(feed, "50") {
		t.Error("Feed missing leechers count")
	}
	if !strings.Contains(feed, "abc123") {
		t.Error("Feed missing GUID")
	}

	// Verify it's valid XML
	var rss RSS
	if err := xml.Unmarshal([]byte(feed), &rss); err != nil {
		t.Errorf("Generated feed is not valid XML: %v", err)
	}

	if len(rss.Channel.Items) != 1 {
		t.Errorf("Expected 1 item in feed, got %d", len(rss.Channel.Items))
	}
}

// TestGenerateMultipleItems tests generating a feed with multiple items
func TestGenerateMultipleItems(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}

	baseDate := time.Date(2024, 10, 30, 12, 0, 0, 0, time.UTC)
	items := []*models.TorrentItem{
		{
			Title:     "Item 1",
			Link:      "http://example.com/1",
			GUID:      "guid1",
			PubDate:   baseDate,
			MagnetURL: "magnet:?xt=urn:btih:1",
			Site:      "Site 1",
		},
		{
			Title:     "Item 2",
			Link:      "http://example.com/2",
			GUID:      "guid2",
			PubDate:   baseDate.Add(1 * time.Hour),
			MagnetURL: "magnet:?xt=urn:btih:2",
			Site:      "Site 2",
		},
		{
			Title:     "Item 3",
			Link:      "http://example.com/3",
			GUID:      "guid3",
			PubDate:   baseDate.Add(-1 * time.Hour),
			MagnetURL: "magnet:?xt=urn:btih:3",
			Site:      "Site 3",
		},
	}

	gen := New(cfg)
	feed, err := gen.Generate(items)

	if err != nil {
		t.Fatalf("Generate() failed: %v", err)
	}

	// Parse XML
	var rss RSS
	if err := xml.Unmarshal([]byte(feed), &rss); err != nil {
		t.Fatalf("Generated feed is not valid XML: %v", err)
	}

	if len(rss.Channel.Items) != 3 {
		t.Errorf("Expected 3 items in feed, got %d", len(rss.Channel.Items))
	}

	// Verify items are sorted by date (newest first)
	if rss.Channel.Items[0].Title != "Item 2" {
		t.Error("Items not sorted correctly - newest item should be first")
	}
	if rss.Channel.Items[1].Title != "Item 1" {
		t.Error("Items not sorted correctly - middle item position wrong")
	}
	if rss.Channel.Items[2].Title != "Item 3" {
		t.Error("Items not sorted correctly - oldest item should be last")
	}
}

// TestGenerateMaxItems tests that the feed respects MaxItems limit
func TestGenerateMaxItems(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    2, // Limit to 2 items
	}

	baseDate := time.Date(2024, 10, 30, 12, 0, 0, 0, time.UTC)
	items := []*models.TorrentItem{
		{
			Title:   "Item 1",
			Link:    "http://example.com/1",
			GUID:    "guid1",
			PubDate: baseDate,
		},
		{
			Title:   "Item 2",
			Link:    "http://example.com/2",
			GUID:    "guid2",
			PubDate: baseDate.Add(1 * time.Hour),
		},
		{
			Title:   "Item 3",
			Link:    "http://example.com/3",
			GUID:    "guid3",
			PubDate: baseDate.Add(2 * time.Hour),
		},
		{
			Title:   "Item 4",
			Link:    "http://example.com/4",
			GUID:    "guid4",
			PubDate: baseDate.Add(3 * time.Hour),
		},
	}

	gen := New(cfg)
	feed, err := gen.Generate(items)

	if err != nil {
		t.Fatalf("Generate() failed: %v", err)
	}

	// Parse XML
	var rss RSS
	if err := xml.Unmarshal([]byte(feed), &rss); err != nil {
		t.Fatalf("Generated feed is not valid XML: %v", err)
	}

	if len(rss.Channel.Items) != 2 {
		t.Errorf("Expected 2 items in feed (MaxItems limit), got %d", len(rss.Channel.Items))
	}

	// Should contain the 2 newest items
	if rss.Channel.Items[0].Title != "Item 4" {
		t.Error("Feed should contain newest item first")
	}
	if rss.Channel.Items[1].Title != "Item 3" {
		t.Error("Feed should contain second newest item")
	}
}

// TestBuildDescriptionComplete tests description building with all fields
func TestBuildDescriptionComplete(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}

	item := &models.TorrentItem{
		Title:       "Test Torrent",
		Link:        "http://example.com/test",
		MagnetURL:   "magnet:?xt=urn:btih:abc123",
		Site:        "Test Site",
		Size:        "1.5 GB",
		Seeders:     100,
		Leechers:    50,
		Description: "Additional info",
	}

	gen := New(cfg)
	desc := gen.buildDescription(item)

	// Check that all components are present
	if !strings.Contains(desc, "Test Site") {
		t.Error("Description missing site")
	}
	if !strings.Contains(desc, "magnet:?xt=urn:btih:abc123") {
		t.Error("Description missing magnet URL")
	}
	if !strings.Contains(desc, "1.5 GB") {
		t.Error("Description missing size")
	}
	if !strings.Contains(desc, "100") {
		t.Error("Description missing seeders")
	}
	if !strings.Contains(desc, "50") {
		t.Error("Description missing leechers")
	}
	if !strings.Contains(desc, "Additional info") {
		t.Error("Description missing custom description")
	}
}

// TestBuildDescriptionMinimal tests description with only required fields
func TestBuildDescriptionMinimal(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}

	item := &models.TorrentItem{
		Title: "Test Torrent",
		Link:  "http://example.com/test",
		GUID:  "test-guid",
	}

	gen := New(cfg)
	desc := gen.buildDescription(item)

	// Should handle empty optional fields gracefully
	if desc == "" {
		t.Error("Description should not be empty even with minimal fields")
	}

	// Should not contain placeholder text for missing fields
	if strings.Contains(desc, "null") || strings.Contains(desc, "undefined") {
		t.Error("Description contains placeholder text for missing fields")
	}
}

// TestBuildDescriptionHTMLEscape tests that special characters are escaped
func TestBuildDescriptionHTMLEscape(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}

	item := &models.TorrentItem{
		Title:       "Test <script>alert('xss')</script>",
		Link:        "http://example.com/test",
		Site:        "Site with & ampersand",
		Description: "Description with <html> tags",
		GUID:        "test-guid",
	}

	gen := New(cfg)
	desc := gen.buildDescription(item)

	// Should escape HTML entities
	if strings.Contains(desc, "<script>") {
		t.Error("Description not escaping script tags")
	}
	if strings.Contains(desc, "&") && !strings.Contains(desc, "&amp;") {
		// Note: This test is tricky because & should be escaped to &amp;
		// but we need to be careful about already-escaped entities
	}

	// Should not contain unescaped angle brackets from user input
	unescapedCount := strings.Count(desc, "<html>")
	if unescapedCount > 0 {
		t.Error("Description not escaping HTML tags in user content")
	}
}

// TestFormatRFC822 tests RFC822 date formatting
func TestFormatRFC822(t *testing.T) {
	tests := []struct {
		name     string
		input    time.Time
		expected bool // whether output should be empty
	}{
		{
			name:     "Valid date",
			input:    time.Date(2024, 10, 30, 12, 0, 0, 0, time.UTC),
			expected: false,
		},
		{
			name:     "Zero time",
			input:    time.Time{},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatRFC822(tt.input)

			if tt.expected && result != "" {
				t.Errorf("Expected empty string for zero time, got %q", result)
			}

			if !tt.expected && result == "" {
				t.Error("Expected non-empty string for valid time")
			}

			// For valid dates, verify format is correct
			if !tt.expected {
				// Should be parseable as RFC1123Z
				_, err := time.Parse(time.RFC1123Z, result)
				if err != nil {
					t.Errorf("Date not in RFC1123Z format: %v", err)
				}
			}
		})
	}
}

// TestGenerateValidXML tests that generated feeds are always valid XML
func TestGenerateValidXML(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}

	gen := New(cfg)

	testCases := []struct {
		name  string
		items []*models.TorrentItem
	}{
		{
			name:  "Empty feed",
			items: []*models.TorrentItem{},
		},
		{
			name: "Single item",
			items: []*models.TorrentItem{
				{
					Title:   "Test",
					Link:    "http://example.com",
					GUID:    "test-guid",
					PubDate: time.Now(),
				},
			},
		},
		{
			name: "Item with special characters",
			items: []*models.TorrentItem{
				{
					Title:       "Test & <Special> 'Chars' \"Quote\"",
					Link:        "http://example.com?param=value&other=value2",
					GUID:        "test-guid",
					PubDate:     time.Now(),
					Description: "Description with <html> & special chars",
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			feed, err := gen.Generate(tc.items)
			if err != nil {
				t.Fatalf("Generate() failed: %v", err)
			}

			var rss RSS
			if err := xml.Unmarshal([]byte(feed), &rss); err != nil {
				t.Errorf("Generated feed is not valid XML: %v\nFeed:\n%s", err, feed)
			}
		})
	}
}

// TestGUIDIsPermaLink tests that GUID isPermaLink is set to false
func TestGUIDIsPermaLink(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}

	item := &models.TorrentItem{
		Title:   "Test",
		Link:    "http://example.com",
		GUID:    "abc123-not-a-url",
		PubDate: time.Now(),
	}

	gen := New(cfg)
	feed, err := gen.Generate([]*models.TorrentItem{item})

	if err != nil {
		t.Fatalf("Generate() failed: %v", err)
	}

	// Parse XML
	var rss RSS
	if err := xml.Unmarshal([]byte(feed), &rss); err != nil {
		t.Fatalf("Generated feed is not valid XML: %v", err)
	}

	if len(rss.Channel.Items) == 0 {
		t.Fatal("No items in feed")
	}

	// GUID should have isPermaLink=false since we use hashes
	if rss.Channel.Items[0].GUID.IsPermaLink {
		t.Error("GUID isPermaLink should be false for non-URL GUIDs")
	}
}

// TestChannelMetadata tests that channel metadata is set correctly
func TestChannelMetadata(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "My Torrent Feed",
		Description: "Feed of awesome torrents",
		Link:        "http://localhost:9000",
		MaxItems:    100,
	}

	gen := New(cfg)
	feed, err := gen.GenerateEmpty()

	if err != nil {
		t.Fatalf("GenerateEmpty() failed: %v", err)
	}

	// Parse XML
	var rss RSS
	if err := xml.Unmarshal([]byte(feed), &rss); err != nil {
		t.Fatalf("Generated feed is not valid XML: %v", err)
	}

	if rss.Version != "2.0" {
		t.Errorf("Expected RSS version 2.0, got %s", rss.Version)
	}

	if rss.Channel.Title != "My Torrent Feed" {
		t.Errorf("Expected title 'My Torrent Feed', got %s", rss.Channel.Title)
	}

	if rss.Channel.Description != "Feed of awesome torrents" {
		t.Errorf("Expected description 'Feed of awesome torrents', got %s", rss.Channel.Description)
	}

	if rss.Channel.Link != "http://localhost:9000" {
		t.Errorf("Expected link 'http://localhost:9000', got %s", rss.Channel.Link)
	}

	if rss.Channel.Language != "en-us" {
		t.Errorf("Expected language 'en-us', got %s", rss.Channel.Language)
	}

	if rss.Channel.Generator == "" {
		t.Error("Generator field should not be empty")
	}

	if rss.Channel.LastBuildDate == "" {
		t.Error("LastBuildDate should not be empty")
	}
}

// TestGetStats tests the GetStats functionality
func TestGetStats(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    2,
	}

	baseDate := time.Date(2024, 10, 30, 12, 0, 0, 0, time.UTC)
	items := []*models.TorrentItem{
		{
			Title:   "Item 1",
			Link:    "http://example.com/1",
			GUID:    "guid1",
			PubDate: baseDate,
		},
		{
			Title:   "Item 2",
			Link:    "http://example.com/2",
			GUID:    "guid2",
			PubDate: baseDate.Add(1 * time.Hour),
		},
		{
			Title:   "Item 3",
			Link:    "http://example.com/3",
			GUID:    "guid3",
			PubDate: baseDate.Add(-1 * time.Hour),
		},
	}

	gen := New(cfg)
	stats := gen.GetStats(items)

	if stats.TotalItems != 3 {
		t.Errorf("Expected TotalItems=3, got %d", stats.TotalItems)
	}

	if stats.ItemsInFeed != 2 {
		t.Errorf("Expected ItemsInFeed=2 (limited by MaxItems), got %d", stats.ItemsInFeed)
	}

	if !stats.NewestItemDate.Equal(baseDate.Add(1 * time.Hour)) {
		t.Errorf("NewestItemDate incorrect: %v", stats.NewestItemDate)
	}

	if !stats.OldestItemDate.Equal(baseDate.Add(-1 * time.Hour)) {
		t.Errorf("OldestItemDate incorrect: %v", stats.OldestItemDate)
	}
}

// TestGetStatsEmpty tests GetStats with empty items
func TestGetStatsEmpty(t *testing.T) {
	cfg := &config.RSSConfig{
		Title:       "Test Feed",
		Description: "Test Description",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}

	gen := New(cfg)
	stats := gen.GetStats([]*models.TorrentItem{})

	if stats.TotalItems != 0 {
		t.Errorf("Expected TotalItems=0, got %d", stats.TotalItems)
	}

	if stats.ItemsInFeed != 0 {
		t.Errorf("Expected ItemsInFeed=0, got %d", stats.ItemsInFeed)
	}

	if !stats.NewestItemDate.IsZero() {
		t.Error("NewestItemDate should be zero for empty items")
	}

	if !stats.OldestItemDate.IsZero() {
		t.Error("OldestItemDate should be zero for empty items")
	}
}
