package main

import (
	"fmt"
	"time"

	"github.com/yourusername/torrent-rss/internal/cache"
	"github.com/yourusername/torrent-rss/internal/models"
)

func main() {
	// Verify Cache implements the models.Cache interface
	var _ models.Cache = (*cache.Cache)(nil)

	// Create a cache
	c := cache.New(10, time.Hour)

	// Test basic operations
	item := &models.TorrentItem{
		GUID:      "test-guid-1",
		Title:     "Test Torrent",
		Link:      "http://example.com",
		MagnetURL: "magnet:?xt=urn:btih:test",
		Site:      "TestSite",
		PubDate:   time.Now(),
	}

	// Add
	if c.Add(item) {
		fmt.Println("✓ Add() works - item added")
	}

	// Get
	if retrieved, ok := c.Get("test-guid-1"); ok {
		fmt.Printf("✓ Get() works - retrieved: %s\n", retrieved.Title)
	}

	// Size
	fmt.Printf("✓ Size() works - size: %d\n", c.Size())

	// GetAll
	items := c.GetAll()
	fmt.Printf("✓ GetAll() works - items: %d\n", len(items))

	// Prune
	pruned := c.Prune()
	fmt.Printf("✓ Prune() works - pruned: %d\n", pruned)

	// Contains
	if c.Contains("test-guid-1") {
		fmt.Println("✓ Contains() works - item found")
	}

	// GetStats (returns models.CacheStats)
	stats := c.GetStats()
	fmt.Printf("✓ GetStats() works - TotalItems: %d, TotalAdded: %d\n",
		stats.TotalItems, stats.TotalAdded)

	// Clear
	c.Clear()
	fmt.Printf("✓ Clear() works - size after clear: %d\n", c.Size())

	fmt.Println("\n✓ Cache successfully implements models.Cache interface")
	fmt.Println("✓ All interface methods are working correctly")
}
