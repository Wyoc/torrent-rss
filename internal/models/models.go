package models

import (
	"context"
	"time"

	"github.com/yourusername/torrent-rss/internal/config"
)

// TorrentItem represents a single torrent with all metadata.
// It contains all information scraped from torrent sites including
// magnet links, seeders/leechers count, and publication dates.
type TorrentItem struct {
	// Title is the name/title of the torrent
	Title string

	// Link is the URL to the details page on the source site
	Link string

	// MagnetURL is the magnet link for downloading the torrent
	MagnetURL string

	// Site is the name of the source site where this torrent was scraped from
	Site string

	// PubDate is the publication date or scrape date of the torrent
	PubDate time.Time

	// Description contains additional information about the torrent
	Description string

	// GUID is a unique identifier (typically the magnet URL or info hash)
	GUID string

	// Size is the file size (optional, format may vary by site)
	Size string

	// Seeders is the number of seeders (optional)
	Seeders int

	// Leechers is the number of leechers (optional)
	Leechers int
}

// Scraper defines the interface that all scraping engines must implement.
// Each site-specific scraper should implement this interface to provide
// a consistent API for fetching torrent data.
type Scraper interface {
	// Scrape fetches torrents from a site based on the provided configuration.
	// It returns a slice of TorrentItems or an error if the scraping fails.
	// The context can be used to cancel long-running scrape operations.
	Scrape(ctx context.Context, site config.SiteConfig) ([]TorrentItem, error)
}

// ScrapeResult represents the result of a scrape operation for a single site.
// It contains the scraped items along with metadata about the operation such as
// timing information and any errors that occurred.
type ScrapeResult struct {
	// Site is the name of the site that was scraped
	Site string

	// Items contains all the torrents that were successfully scraped
	Items []TorrentItem

	// Error contains any error that occurred during scraping (nil if successful)
	Error error

	// Timestamp is when the scrape operation started
	Timestamp time.Time

	// Duration is how long the scrape operation took to complete
	Duration time.Duration
}

// Cache defines the interface for cache implementations.
// The cache stores recently seen torrents to avoid duplicates in RSS feeds
// and to track which items have already been processed.
type Cache interface {
	// Add inserts a torrent item into the cache.
	// Returns true if the item was added, false if it already exists.
	Add(item *TorrentItem) bool

	// Get retrieves a torrent item from the cache by its GUID.
	// Returns the item and true if found, nil and false otherwise.
	Get(guid string) (*TorrentItem, bool)

	// GetAll returns all torrent items currently in the cache.
	GetAll() []*TorrentItem

	// Prune removes expired items from the cache based on the cache's retention policy.
	// Returns the number of items that were removed.
	Prune() int

	// Size returns the current number of items in the cache.
	Size() int
}
