package rss

import (
	"encoding/xml"
	"fmt"
	"html"
	"sort"
	"strings"
	"time"

	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/models"
)

// Generator generates RSS 2.0 feeds from torrent items.
// It is thread-safe and can be reused for multiple feed generations.
type Generator struct {
	config *config.RSSConfig
}

// RSS represents the root RSS 2.0 feed structure
type RSS struct {
	XMLName xml.Name `xml:"rss"`
	Version string   `xml:"version,attr"`
	Channel *Channel `xml:"channel"`
}

// Channel represents an RSS 2.0 channel
type Channel struct {
	Title         string `xml:"title"`
	Link          string `xml:"link"`
	Description   string `xml:"description"`
	Language      string `xml:"language,omitempty"`
	PubDate       string `xml:"pubDate,omitempty"`
	LastBuildDate string `xml:"lastBuildDate"`
	Generator     string `xml:"generator"`
	Items         []Item `xml:"item"`
}

// Item represents an RSS 2.0 item
type Item struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
	GUID        GUID   `xml:"guid"`
}

// GUID represents an RSS 2.0 GUID element
type GUID struct {
	IsPermaLink bool   `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

// New creates a new RSS feed generator with the given configuration.
//
// Parameters:
//   - cfg: RSS configuration containing feed metadata (title, description, etc.)
//
// Returns:
//   - A pointer to a new Generator instance
func New(cfg *config.RSSConfig) *Generator {
	return &Generator{
		config: cfg,
	}
}

// Generate creates an RSS 2.0 feed from a slice of torrent items.
// Items are sorted by publication date (newest first) and limited to
// the configured MaxItems. The generated XML is properly formatted with
// indentation for readability.
//
// Parameters:
//   - items: Slice of TorrentItem pointers to include in the feed
//
// Returns:
//   - RSS feed as XML string
//   - Error if XML marshaling fails
//
// Thread-safe: Safe for concurrent use
func (g *Generator) Generate(items []*models.TorrentItem) (string, error) {
	// Sort items by publication date (newest first)
	sortedItems := make([]*models.TorrentItem, len(items))
	copy(sortedItems, items)
	sort.Slice(sortedItems, func(i, j int) bool {
		return sortedItems[i].PubDate.After(sortedItems[j].PubDate)
	})

	// Limit to MaxItems
	if len(sortedItems) > g.config.MaxItems {
		sortedItems = sortedItems[:g.config.MaxItems]
	}

	// Convert torrent items to RSS items
	rssItems := make([]Item, 0, len(sortedItems))
	for _, item := range sortedItems {
		rssItems = append(rssItems, g.toRSSItem(item))
	}

	// Find the most recent publication date for the channel
	var mostRecentPubDate time.Time
	if len(sortedItems) > 0 {
		mostRecentPubDate = sortedItems[0].PubDate
	}

	// Create RSS structure
	rss := &RSS{
		Version: "2.0",
		Channel: &Channel{
			Title:         g.config.Title,
			Link:          g.config.Link,
			Description:   g.config.Description,
			Language:      "en-us",
			PubDate:       formatRFC822(mostRecentPubDate),
			LastBuildDate: formatRFC822(time.Now()),
			Generator:     "Torrent RSS Service v1.0",
			Items:         rssItems,
		},
	}

	// Marshal to XML with indentation
	output, err := xml.MarshalIndent(rss, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal RSS feed: %w", err)
	}

	// Add XML declaration
	xmlDeclaration := `<?xml version="1.0" encoding="UTF-8"?>` + "\n"
	return xmlDeclaration + string(output), nil
}

// toRSSItem converts a TorrentItem to an RSS Item with formatted description.
// The description includes the magnet link, size, seeders, and leechers information.
func (g *Generator) toRSSItem(item *models.TorrentItem) Item {
	return Item{
		Title:       item.Title,
		Link:        item.Link,
		Description: g.buildDescription(item),
		PubDate:     formatRFC822(item.PubDate),
		GUID: GUID{
			IsPermaLink: false,
			Value:       item.GUID,
		},
	}
}

// buildDescription creates a formatted HTML description for an RSS item.
// It includes all available metadata in a structured format.
func (g *Generator) buildDescription(item *models.TorrentItem) string {
	var parts []string

	// Add site information
	if item.Site != "" {
		parts = append(parts, fmt.Sprintf("<strong>Source:</strong> %s", html.EscapeString(item.Site)))
	}

	// Add magnet link
	if item.MagnetURL != "" {
		parts = append(parts, fmt.Sprintf("<strong>Magnet:</strong> <a href=\"%s\">Download</a>", html.EscapeString(item.MagnetURL)))
	}

	// Add size
	if item.Size != "" {
		parts = append(parts, fmt.Sprintf("<strong>Size:</strong> %s", html.EscapeString(item.Size)))
	}

	// Add seeders and leechers
	if item.Seeders > 0 || item.Leechers > 0 {
		parts = append(parts, fmt.Sprintf("<strong>Seeders:</strong> %d | <strong>Leechers:</strong> %d", item.Seeders, item.Leechers))
	}

	// Add custom description if available
	if item.Description != "" {
		parts = append(parts, fmt.Sprintf("<br/><br/>%s", html.EscapeString(item.Description)))
	}

	// If no metadata is available, provide a minimal description
	if len(parts) == 0 {
		return fmt.Sprintf("Torrent: %s", html.EscapeString(item.Title))
	}

	return strings.Join(parts, "<br/>")
}

// formatRFC822 converts a time.Time to RFC822 format as required by RSS 2.0.
// Returns empty string for zero time values.
func formatRFC822(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	// RFC822 with numeric zone (RFC1123Z is the closest Go constant)
	return t.Format(time.RFC1123Z)
}

// GenerateEmpty creates an empty RSS feed with no items.
// This is useful when there are no torrent items available yet.
//
// Returns:
//   - RSS feed XML string
//   - Error if XML marshaling fails
func (g *Generator) GenerateEmpty() (string, error) {
	return g.Generate([]*models.TorrentItem{})
}

// Stats represents statistics about a generated feed
type Stats struct {
	TotalItems     int
	ItemsInFeed    int
	OldestItemDate time.Time
	NewestItemDate time.Time
}

// GetStats calculates statistics for a slice of torrent items.
// This is useful for monitoring and debugging feed generation.
//
// Parameters:
//   - items: Slice of TorrentItem pointers to analyze
//
// Returns:
//   - Stats structure with feed statistics
func (g *Generator) GetStats(items []*models.TorrentItem) Stats {
	stats := Stats{
		TotalItems: len(items),
	}

	if len(items) == 0 {
		return stats
	}

	// Sort items by publication date
	sortedItems := make([]*models.TorrentItem, len(items))
	copy(sortedItems, items)
	sort.Slice(sortedItems, func(i, j int) bool {
		return sortedItems[i].PubDate.After(sortedItems[j].PubDate)
	})

	// Calculate items that would be in feed
	stats.ItemsInFeed = len(sortedItems)
	if stats.ItemsInFeed > g.config.MaxItems {
		stats.ItemsInFeed = g.config.MaxItems
	}

	// Get oldest and newest dates
	stats.NewestItemDate = sortedItems[0].PubDate
	stats.OldestItemDate = sortedItems[len(sortedItems)-1].PubDate

	return stats
}
