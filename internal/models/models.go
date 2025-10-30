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

// CacheStats contains statistical information about cache operations and state.
// This information is useful for monitoring cache performance and debugging issues.
type CacheStats struct {
	// TotalItems is the current number of items in the cache
	TotalItems int

	// TotalAdded is the cumulative count of items added since cache creation
	TotalAdded int64

	// TotalHits is the number of successful Get() calls
	TotalHits int64

	// TotalMisses is the number of unsuccessful Get() calls
	TotalMisses int64

	// TotalPruned is the cumulative count of items removed by Prune()
	TotalPruned int64

	// LastUpdate is the timestamp of the most recent Add() operation
	LastUpdate time.Time

	// LastPrune is the timestamp of the most recent Prune() operation
	LastPrune time.Time

	// CreatedAt is when the cache was initialized
	CreatedAt time.Time
}

// Cache defines the interface for cache implementations.
// The cache stores recently seen torrents to avoid duplicates in RSS feeds
// and to track which items have already been processed.
//
// Thread-Safety: All methods MUST be safe for concurrent access from multiple
// goroutines. Implementations should use appropriate synchronization primitives
// (e.g., sync.RWMutex) to ensure data consistency.
//
// TTL-Based Expiration: The cache uses a time-to-live (TTL) mechanism where items
// are automatically considered expired after a configured duration. The Prune()
// method removes expired items, but implementations may also lazily remove items
// during other operations if desired.
//
// Example Usage:
//
//	cache := NewMemoryCache(24 * time.Hour)
//
//	// Add items from scraping
//	for _, item := range scrapedItems {
//	    if cache.Add(&item) {
//	        log.Printf("Added new item: %s", item.Title)
//	    }
//	}
//
//	// Check for duplicates before processing
//	if cache.Contains(item.GUID) {
//	    log.Printf("Skipping duplicate: %s", item.GUID)
//	    continue
//	}
//
//	// Periodically remove expired items
//	removed := cache.Prune()
//	log.Printf("Pruned %d expired items", removed)
//
//	// Monitor cache performance
//	stats := cache.GetStats()
//	hitRate := float64(stats.TotalHits) / float64(stats.TotalHits + stats.TotalMisses)
//	log.Printf("Cache hit rate: %.2f%%", hitRate * 100)
type Cache interface {
	// Add inserts a torrent item into the cache.
	// Returns true if the item was added (new), false if it already exists (duplicate).
	//
	// Thread-Safety: Safe for concurrent use.
	//
	// The item's GUID is used as the unique identifier. If an item with the same
	// GUID already exists, the cache is not modified and false is returned.
	// The timestamp of the addition is recorded for TTL expiration tracking.
	//
	// Example:
	//   if cache.Add(&item) {
	//       log.Printf("New torrent added: %s", item.Title)
	//   } else {
	//       log.Printf("Duplicate torrent skipped: %s", item.Title)
	//   }
	Add(item *TorrentItem) bool

	// Get retrieves a torrent item from the cache by its GUID.
	// Returns the item and true if found, nil and false otherwise.
	//
	// Thread-Safety: Safe for concurrent use.
	//
	// This method counts as a cache "hit" if the item is found, or a "miss" if not found.
	// These statistics can be retrieved via GetStats().
	//
	// Note: Expired items may still be returned by Get() until Prune() is called.
	// Implementations may choose to lazily remove expired items during Get(), but
	// this is not required by the interface.
	//
	// Example:
	//   if item, found := cache.Get("abc123"); found {
	//       log.Printf("Found cached item: %s", item.Title)
	//   }
	Get(guid string) (*TorrentItem, bool)

	// GetAll returns all torrent items currently in the cache.
	// The returned slice contains copies or references to cached items.
	//
	// Thread-Safety: Safe for concurrent use.
	//
	// Note: This may include expired items that haven't been pruned yet.
	// The returned slice is a snapshot at the time of the call.
	// For large caches, this operation may be expensive.
	//
	// The order of items in the returned slice is implementation-dependent
	// and should not be relied upon.
	GetAll() []*TorrentItem

	// Prune removes expired items from the cache based on the cache's TTL configuration.
	// Returns the number of items that were removed.
	//
	// Thread-Safety: Safe for concurrent use.
	//
	// Items are considered expired if they have been in the cache longer than
	// the configured TTL duration. The TTL is typically set during cache construction
	// based on the config.ScrapingConfig.CacheExpirationHours setting.
	//
	// This method should be called periodically (e.g., after each scrape cycle)
	// to prevent the cache from growing unbounded.
	//
	// Example:
	//   removed := cache.Prune()
	//   if removed > 0 {
	//       log.Printf("Pruned %d expired items from cache", removed)
	//   }
	Prune() int

	// Size returns the current number of items in the cache.
	//
	// Thread-Safety: Safe for concurrent use.
	//
	// Note: This count includes expired items that haven't been pruned yet.
	Size() int

	// Contains checks if an item with the given GUID exists in the cache.
	// Returns true if found, false otherwise.
	//
	// Thread-Safety: Safe for concurrent use.
	//
	// This is more efficient than Get() when you only need to check for existence
	// and don't need the actual item data. Unlike Get(), this method does NOT
	// increment hit/miss statistics.
	//
	// Note: Expired items that haven't been pruned will still return true.
	//
	// Example:
	//   if !cache.Contains(item.GUID) {
	//       // Process new item
	//       processNewTorrent(item)
	//       cache.Add(&item)
	//   }
	Contains(guid string) bool

	// Clear removes all items from the cache, resetting it to an empty state.
	//
	// Thread-Safety: Safe for concurrent use.
	//
	// This operation does NOT reset statistics (hits, misses, total added, etc.).
	// Only the cached items are removed. Use this method carefully as it cannot
	// be undone.
	//
	// Example use cases:
	//   - Configuration changes that require a fresh start
	//   - Manual cache invalidation via admin endpoint
	//   - Testing and development
	//
	// Example:
	//   cache.Clear()
	//   log.Printf("Cache cleared, ready for fresh data")
	Clear()

	// GetStats returns current cache statistics including hit/miss rates,
	// total operations, and timestamps.
	//
	// Thread-Safety: Safe for concurrent use.
	//
	// The returned CacheStats struct is a snapshot of the current state.
	// Implementations should return a copy to prevent external modifications.
	//
	// This method is primarily used by monitoring endpoints (e.g., /stats)
	// to provide insight into cache performance and behavior.
	//
	// Example:
	//   stats := cache.GetStats()
	//   hitRate := float64(stats.TotalHits) / float64(stats.TotalHits + stats.TotalMisses)
	//   log.Printf("Cache stats: %d items, %.2f%% hit rate, last update: %v",
	//       stats.TotalItems, hitRate*100, stats.LastUpdate)
	GetStats() CacheStats
}
