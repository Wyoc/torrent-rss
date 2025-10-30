package cache

import (
	"sync"
	"time"

	"github.com/yourusername/torrent-rss/internal/models"
)

// Cache is a thread-safe in-memory cache for torrent items with TTL-based expiration.
// It provides deduplication based on GUID and automatic pruning of expired items.
// The cache uses a combination of time-based expiration (maxAge) and size-based
// eviction (maxItems) to maintain a bounded memory footprint.
type Cache struct {
	// mu protects all fields in the cache for thread-safe operations
	mu sync.RWMutex

	// items stores cached torrent items indexed by their GUID
	items map[string]*CachedItem

	// maxItems is the maximum number of items allowed in the cache
	// When this limit is reached, oldest items are evicted (FIFO)
	maxItems int

	// maxAge is the maximum age for cached items before they expire
	maxAge time.Duration

	// stats tracks cache statistics for monitoring and debugging
	stats Stats

	// createdAt tracks when the cache was initialized
	createdAt time.Time

	// lastPrune tracks when Prune() was last called
	lastPrune time.Time

	// totalPruned tracks the cumulative number of items removed by Prune()
	totalPruned int64
}

// CachedItem wraps a TorrentItem with metadata for cache management.
// It tracks when the item was added and last accessed for expiration
// and eviction purposes.
type CachedItem struct {
	// Item is the actual torrent item being cached
	Item *models.TorrentItem

	// AddedAt is the timestamp when this item was first added to the cache
	AddedAt time.Time

	// LastAccessed is the timestamp when this item was last accessed via Get()
	// This can be used for LRU eviction strategies
	LastAccessed time.Time
}

// Stats tracks cache statistics for monitoring and debugging purposes.
type Stats struct {
	// ItemsAdded is the total number of items that have been added to the cache
	// This includes both new items and duplicate attempts
	ItemsAdded int64

	// LastUpdate is the timestamp of the most recent cache modification
	LastUpdate time.Time

	// Hits is the number of successful Get() operations (item found)
	Hits int64

	// Misses is the number of failed Get() operations (item not found)
	Misses int64
}

// New creates a new Cache instance with the specified maximum items and age.
// The cache is thread-safe and ready to use immediately after creation.
//
// Parameters:
//   - maxItems: Maximum number of items to store (must be > 0)
//   - maxAge: Maximum age for cached items before expiration (must be > 0)
//
// Returns:
//   - A pointer to a new Cache instance
func New(maxItems int, maxAge time.Duration) *Cache {
	now := time.Now()
	return &Cache{
		items:     make(map[string]*CachedItem),
		maxItems:  maxItems,
		maxAge:    maxAge,
		createdAt: now,
		stats: Stats{
			LastUpdate: now,
		},
	}
}

// Add inserts a torrent item into the cache using its GUID as the key.
// If an item with the same GUID already exists, it is not updated and the
// function returns false. If the cache is at capacity, the oldest item is
// evicted before adding the new one.
//
// Parameters:
//   - item: The TorrentItem to add to the cache (must not be nil)
//
// Returns:
//   - true if the item was added (new item)
//   - false if the item already exists (duplicate)
//
// Thread-safe: Uses write lock
func (c *Cache) Add(item *models.TorrentItem) bool {
	if item == nil {
		return false
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// Check if item already exists (deduplication)
	if _, exists := c.items[item.GUID]; exists {
		return false
	}

	// If at capacity, evict oldest item (FIFO)
	if len(c.items) >= c.maxItems {
		c.evictOldest()
	}

	// Add new item
	now := time.Now()
	c.items[item.GUID] = &CachedItem{
		Item:         item,
		AddedAt:      now,
		LastAccessed: now,
	}

	// Update stats
	c.stats.ItemsAdded++
	c.stats.LastUpdate = now

	return true
}

// Get retrieves a torrent item from the cache by its GUID.
// If found, the item's LastAccessed timestamp is updated.
//
// Parameters:
//   - guid: The unique identifier of the item to retrieve
//
// Returns:
//   - The TorrentItem if found, nil otherwise
//   - true if the item was found, false otherwise
//
// Thread-safe: Uses write lock (due to LastAccessed update)
func (c *Cache) Get(guid string) (*models.TorrentItem, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	cachedItem, exists := c.items[guid]
	if !exists {
		c.stats.Misses++
		return nil, false
	}

	// Check if expired
	if c.isExpired(cachedItem) {
		// Remove expired item
		delete(c.items, guid)
		c.stats.Misses++
		return nil, false
	}

	// Update last accessed time for LRU tracking
	cachedItem.LastAccessed = time.Now()
	c.stats.Hits++

	return cachedItem.Item, true
}

// GetAll returns all non-expired torrent items currently in the cache.
// Expired items are automatically filtered out but not removed from the cache
// (use Prune() to remove them).
//
// Returns:
//   - A slice of pointers to TorrentItems (may be empty)
//
// Thread-safe: Uses read lock
func (c *Cache) GetAll() []*models.TorrentItem {
	c.mu.RLock()
	defer c.mu.RUnlock()

	items := make([]*models.TorrentItem, 0, len(c.items))
	now := time.Now()

	for _, cachedItem := range c.items {
		// Only include non-expired items
		if now.Sub(cachedItem.AddedAt) <= c.maxAge {
			items = append(items, cachedItem.Item)
		}
	}

	return items
}

// Prune removes all expired items from the cache based on the maxAge setting.
// This operation is useful for periodic cache maintenance to free memory.
//
// Returns:
//   - The number of items that were removed
//
// Thread-safe: Uses write lock
func (c *Cache) Prune() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	removed := 0
	now := time.Now()

	for guid, cachedItem := range c.items {
		if now.Sub(cachedItem.AddedAt) > c.maxAge {
			delete(c.items, guid)
			removed++
		}
	}

	if removed > 0 {
		c.totalPruned += int64(removed)
		c.lastPrune = now
	}

	return removed
}

// Size returns the current number of items in the cache, including expired items.
// For the count of non-expired items, use len(GetAll()).
//
// Returns:
//   - The total number of items currently stored
//
// Thread-safe: Uses read lock
func (c *Cache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return len(c.items)
}

// Contains checks if an item with the given GUID exists in the cache.
// Unlike Get(), this method does NOT increment hit/miss statistics and
// does NOT update the LastAccessed timestamp.
//
// Parameters:
//   - guid: The unique identifier to check
//
// Returns:
//   - true if an item with the GUID exists, false otherwise
//
// Thread-safe: Uses read lock
func (c *Cache) Contains(guid string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	_, exists := c.items[guid]
	return exists
}

// GetStats returns a copy of the current cache statistics.
// This is useful for monitoring cache performance and hit rates.
//
// Returns:
//   - A models.CacheStats struct with current statistics
//
// Thread-safe: Uses read lock
func (c *Cache) GetStats() models.CacheStats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return models.CacheStats{
		TotalItems:  len(c.items),
		TotalAdded:  c.stats.ItemsAdded,
		TotalHits:   c.stats.Hits,
		TotalMisses: c.stats.Misses,
		TotalPruned: c.totalPruned,
		LastUpdate:  c.stats.LastUpdate,
		LastPrune:   c.lastPrune,
		CreatedAt:   c.createdAt,
	}
}

// Clear removes all items from the cache.
// This operation resets the cache to an empty state but preserves statistics.
//
// Thread-safe: Uses write lock
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items = make(map[string]*CachedItem)
	c.stats.LastUpdate = time.Now()
}

// evictOldest removes the oldest item from the cache (FIFO eviction).
// This method must be called with the write lock held.
func (c *Cache) evictOldest() {
	if len(c.items) == 0 {
		return
	}

	var oldestGUID string
	var oldestTime time.Time

	// Find the oldest item
	first := true
	for guid, item := range c.items {
		if first || item.AddedAt.Before(oldestTime) {
			oldestGUID = guid
			oldestTime = item.AddedAt
			first = false
		}
	}

	// Remove the oldest item
	if oldestGUID != "" {
		delete(c.items, oldestGUID)
	}
}

// isExpired checks if a cached item has exceeded the maxAge.
// This method must be called with a lock held.
func (c *Cache) isExpired(item *CachedItem) bool {
	return time.Since(item.AddedAt) > c.maxAge
}
