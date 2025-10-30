package cache

import (
	"sync"
	"testing"
	"time"

	"github.com/yourusername/torrent-rss/internal/models"
)

// Helper function to create a test TorrentItem
func createTestItem(guid, title string) *models.TorrentItem {
	return &models.TorrentItem{
		GUID:      guid,
		Title:     title,
		Link:      "http://example.com/" + guid,
		MagnetURL: "magnet:?xt=urn:btih:" + guid,
		Site:      "TestSite",
		PubDate:   time.Now(),
		Seeders:   10,
		Leechers:  5,
	}
}

// TestNew verifies that a new cache is properly initialized
func TestNew(t *testing.T) {
	maxItems := 100
	maxAge := 24 * time.Hour

	cache := New(maxItems, maxAge)

	if cache == nil {
		t.Fatal("New() returned nil")
	}

	if cache.maxItems != maxItems {
		t.Errorf("maxItems = %d, want %d", cache.maxItems, maxItems)
	}

	if cache.maxAge != maxAge {
		t.Errorf("maxAge = %v, want %v", cache.maxAge, maxAge)
	}

	if cache.items == nil {
		t.Error("items map was not initialized")
	}

	if cache.Size() != 0 {
		t.Errorf("Size() = %d, want 0", cache.Size())
	}

	stats := cache.GetStats()
	if stats.TotalAdded != 0 {
		t.Errorf("TotalAdded = %d, want 0", stats.TotalAdded)
	}
	if stats.TotalItems != 0 {
		t.Errorf("TotalItems = %d, want 0", stats.TotalItems)
	}
}

// TestAdd_NewItem verifies that adding a new item works correctly
func TestAdd_NewItem(t *testing.T) {
	cache := New(10, time.Hour)
	item := createTestItem("guid1", "Test Torrent")

	added := cache.Add(item)

	if !added {
		t.Error("Add() returned false for new item, want true")
	}

	if cache.Size() != 1 {
		t.Errorf("Size() = %d, want 1", cache.Size())
	}

	stats := cache.GetStats()
	if stats.TotalAdded != 1 {
		t.Errorf("TotalAdded = %d, want 1", stats.TotalAdded)
	}
}

// TestAdd_Duplicate verifies that duplicate items are rejected
func TestAdd_Duplicate(t *testing.T) {
	cache := New(10, time.Hour)
	item := createTestItem("guid1", "Test Torrent")

	// Add first time
	if !cache.Add(item) {
		t.Fatal("First Add() returned false, want true")
	}

	// Try to add duplicate
	added := cache.Add(item)

	if added {
		t.Error("Add() returned true for duplicate, want false")
	}

	if cache.Size() != 1 {
		t.Errorf("Size() = %d, want 1", cache.Size())
	}

	stats := cache.GetStats()
	if stats.TotalAdded != 1 {
		t.Errorf("TotalAdded = %d, want 1", stats.TotalAdded)
	}
}

// TestAdd_NilItem verifies that adding nil is handled safely
func TestAdd_NilItem(t *testing.T) {
	cache := New(10, time.Hour)

	added := cache.Add(nil)

	if added {
		t.Error("Add(nil) returned true, want false")
	}

	if cache.Size() != 0 {
		t.Errorf("Size() = %d, want 0", cache.Size())
	}
}

// TestGet_ExistingItem verifies retrieval of existing items
func TestGet_ExistingItem(t *testing.T) {
	cache := New(10, time.Hour)
	item := createTestItem("guid1", "Test Torrent")

	cache.Add(item)

	retrieved, found := cache.Get("guid1")

	if !found {
		t.Error("Get() returned false for existing item, want true")
	}

	if retrieved == nil {
		t.Fatal("Get() returned nil item")
	}

	if retrieved.GUID != item.GUID {
		t.Errorf("Retrieved GUID = %s, want %s", retrieved.GUID, item.GUID)
	}

	if retrieved.Title != item.Title {
		t.Errorf("Retrieved Title = %s, want %s", retrieved.Title, item.Title)
	}

	stats := cache.GetStats()
	if stats.TotalHits != 1 {
		t.Errorf("TotalHits = %d, want 1", stats.TotalHits)
	}
	if stats.TotalMisses != 0 {
		t.Errorf("TotalMisses = %d, want 0", stats.TotalMisses)
	}
}

// TestGet_NonExistentItem verifies that missing items return correctly
func TestGet_NonExistentItem(t *testing.T) {
	cache := New(10, time.Hour)

	retrieved, found := cache.Get("nonexistent")

	if found {
		t.Error("Get() returned true for non-existent item, want false")
	}

	if retrieved != nil {
		t.Error("Get() returned non-nil item for non-existent GUID")
	}

	stats := cache.GetStats()
	if stats.TotalMisses != 1 {
		t.Errorf("TotalMisses = %d, want 1", stats.TotalMisses)
	}
	if stats.TotalHits != 0 {
		t.Errorf("TotalHits = %d, want 0", stats.TotalHits)
	}
}

// TestGet_UpdatesLastAccessed verifies that Get() updates LastAccessed
func TestGet_UpdatesLastAccessed(t *testing.T) {
	cache := New(10, time.Hour)
	item := createTestItem("guid1", "Test Torrent")

	cache.Add(item)
	time.Sleep(10 * time.Millisecond)

	// Get the cached item to check LastAccessed was updated
	cache.mu.RLock()
	cachedItem := cache.items["guid1"]
	initialAccess := cachedItem.LastAccessed
	cache.mu.RUnlock()

	time.Sleep(10 * time.Millisecond)
	cache.Get("guid1")

	cache.mu.RLock()
	updatedAccess := cache.items["guid1"].LastAccessed
	cache.mu.RUnlock()

	if !updatedAccess.After(initialAccess) {
		t.Error("LastAccessed was not updated by Get()")
	}
}

// TestGetAll_MultipleItems verifies that GetAll returns all items
func TestGetAll_MultipleItems(t *testing.T) {
	cache := New(10, time.Hour)

	items := []*models.TorrentItem{
		createTestItem("guid1", "Torrent 1"),
		createTestItem("guid2", "Torrent 2"),
		createTestItem("guid3", "Torrent 3"),
	}

	for _, item := range items {
		cache.Add(item)
	}

	allItems := cache.GetAll()

	if len(allItems) != len(items) {
		t.Errorf("GetAll() returned %d items, want %d", len(allItems), len(items))
	}

	// Verify all GUIDs are present
	guids := make(map[string]bool)
	for _, item := range allItems {
		guids[item.GUID] = true
	}

	for _, item := range items {
		if !guids[item.GUID] {
			t.Errorf("GetAll() missing item with GUID %s", item.GUID)
		}
	}
}

// TestGetAll_EmptyCache verifies that GetAll works with empty cache
func TestGetAll_EmptyCache(t *testing.T) {
	cache := New(10, time.Hour)

	allItems := cache.GetAll()

	if allItems == nil {
		t.Error("GetAll() returned nil, want empty slice")
	}

	if len(allItems) != 0 {
		t.Errorf("GetAll() returned %d items, want 0", len(allItems))
	}
}

// TestGetAll_FiltersExpired verifies that GetAll excludes expired items
func TestGetAll_FiltersExpired(t *testing.T) {
	cache := New(10, 50*time.Millisecond)

	// Add items
	cache.Add(createTestItem("guid1", "Recent Item"))
	cache.Add(createTestItem("guid2", "Old Item"))

	// Wait for items to expire
	time.Sleep(100 * time.Millisecond)

	// Add a fresh item
	cache.Add(createTestItem("guid3", "Fresh Item"))

	allItems := cache.GetAll()

	// Should only return the fresh item
	if len(allItems) != 1 {
		t.Errorf("GetAll() returned %d items, want 1 (only non-expired)", len(allItems))
	}

	if len(allItems) > 0 && allItems[0].GUID != "guid3" {
		t.Errorf("GetAll() returned GUID %s, want guid3", allItems[0].GUID)
	}
}

// TestPrune_RemovesExpiredItems verifies that Prune removes expired items
func TestPrune_RemovesExpiredItems(t *testing.T) {
	cache := New(10, 50*time.Millisecond)

	// Add items
	cache.Add(createTestItem("guid1", "Old Item 1"))
	cache.Add(createTestItem("guid2", "Old Item 2"))

	// Wait for expiration
	time.Sleep(100 * time.Millisecond)

	// Add fresh item
	cache.Add(createTestItem("guid3", "Fresh Item"))

	// Prune should remove 2 expired items
	removed := cache.Prune()

	if removed != 2 {
		t.Errorf("Prune() removed %d items, want 2", removed)
	}

	if cache.Size() != 1 {
		t.Errorf("Size() = %d after Prune(), want 1", cache.Size())
	}
}

// TestPrune_NoExpiredItems verifies Prune when nothing needs removal
func TestPrune_NoExpiredItems(t *testing.T) {
	cache := New(10, time.Hour)

	cache.Add(createTestItem("guid1", "Fresh Item 1"))
	cache.Add(createTestItem("guid2", "Fresh Item 2"))

	removed := cache.Prune()

	if removed != 0 {
		t.Errorf("Prune() removed %d items, want 0", removed)
	}

	if cache.Size() != 2 {
		t.Errorf("Size() = %d after Prune(), want 2", cache.Size())
	}
}

// TestGet_ExpiredItem verifies that Get removes expired items
func TestGet_ExpiredItem(t *testing.T) {
	cache := New(10, 50*time.Millisecond)

	item := createTestItem("guid1", "Old Item")
	cache.Add(item)

	// Wait for expiration
	time.Sleep(100 * time.Millisecond)

	// Get should detect expiration and remove item
	retrieved, found := cache.Get("guid1")

	if found {
		t.Error("Get() returned true for expired item, want false")
	}

	if retrieved != nil {
		t.Error("Get() returned non-nil for expired item")
	}

	// Item should be removed from cache
	if cache.Size() != 0 {
		t.Errorf("Size() = %d after Get() of expired item, want 0", cache.Size())
	}

	stats := cache.GetStats()
	if stats.TotalMisses != 1 {
		t.Errorf("TotalMisses = %d, want 1", stats.TotalMisses)
	}
}

// TestSize verifies that Size returns correct count
func TestSize(t *testing.T) {
	cache := New(10, time.Hour)

	if cache.Size() != 0 {
		t.Errorf("Initial Size() = %d, want 0", cache.Size())
	}

	// Add items
	for i := 1; i <= 5; i++ {
		cache.Add(createTestItem("guid"+string(rune(i)), "Item"))
	}

	if cache.Size() != 5 {
		t.Errorf("Size() = %d after adding 5 items, want 5", cache.Size())
	}
}

// TestContains verifies the Contains method
func TestContains(t *testing.T) {
	cache := New(10, time.Hour)

	// Check non-existent item
	if cache.Contains("nonexistent") {
		t.Error("Contains() returned true for non-existent item, want false")
	}

	// Add item
	item := createTestItem("guid1", "Test Item")
	cache.Add(item)

	// Check existing item
	if !cache.Contains("guid1") {
		t.Error("Contains() returned false for existing item, want true")
	}

	// Verify Contains doesn't affect stats (unlike Get)
	initialStats := cache.GetStats()

	// Call Contains multiple times
	cache.Contains("guid1")
	cache.Contains("guid1")
	cache.Contains("nonexistent")

	finalStats := cache.GetStats()

	// Stats should not change
	if finalStats.TotalHits != initialStats.TotalHits {
		t.Errorf("Contains() changed TotalHits: %d -> %d, should be unchanged",
			initialStats.TotalHits, finalStats.TotalHits)
	}
	if finalStats.TotalMisses != initialStats.TotalMisses {
		t.Errorf("Contains() changed TotalMisses: %d -> %d, should be unchanged",
			initialStats.TotalMisses, finalStats.TotalMisses)
	}
}

// TestContains_ExpiredItem verifies Contains with expired items
func TestContains_ExpiredItem(t *testing.T) {
	cache := New(10, 50*time.Millisecond)

	item := createTestItem("guid1", "Old Item")
	cache.Add(item)

	// Item should exist initially
	if !cache.Contains("guid1") {
		t.Error("Contains() returned false for fresh item, want true")
	}

	// Wait for expiration
	time.Sleep(100 * time.Millisecond)

	// Contains still returns true for expired items (until pruned)
	if !cache.Contains("guid1") {
		t.Error("Contains() returned false for expired item, want true (not yet pruned)")
	}

	// After pruning, it should not exist
	cache.Prune()
	if cache.Contains("guid1") {
		t.Error("Contains() returned true after pruning, want false")
	}
}

// TestEviction_FIFO verifies FIFO eviction when maxItems is reached
func TestEviction_FIFO(t *testing.T) {
	cache := New(3, time.Hour) // Max 3 items

	// Add 3 items
	item1 := createTestItem("guid1", "Item 1")
	item2 := createTestItem("guid2", "Item 2")
	item3 := createTestItem("guid3", "Item 3")

	cache.Add(item1)
	time.Sleep(10 * time.Millisecond) // Ensure different timestamps
	cache.Add(item2)
	time.Sleep(10 * time.Millisecond)
	cache.Add(item3)

	if cache.Size() != 3 {
		t.Fatalf("Size() = %d after adding 3 items, want 3", cache.Size())
	}

	// Add 4th item - should evict oldest (item1)
	item4 := createTestItem("guid4", "Item 4")
	cache.Add(item4)

	if cache.Size() != 3 {
		t.Errorf("Size() = %d after adding 4th item, want 3", cache.Size())
	}

	// item1 should be evicted
	_, found := cache.Get("guid1")
	if found {
		t.Error("guid1 still in cache after eviction, should be removed")
	}

	// Other items should still be present
	for _, guid := range []string{"guid2", "guid3", "guid4"} {
		if _, found := cache.Get(guid); !found {
			t.Errorf("%s not found in cache, should be present", guid)
		}
	}
}

// TestClear verifies that Clear removes all items
func TestClear(t *testing.T) {
	cache := New(10, time.Hour)

	// Add items
	for i := 1; i <= 5; i++ {
		cache.Add(createTestItem("guid"+string(rune(i)), "Item"))
	}

	cache.Clear()

	if cache.Size() != 0 {
		t.Errorf("Size() = %d after Clear(), want 0", cache.Size())
	}

	items := cache.GetAll()
	if len(items) != 0 {
		t.Errorf("GetAll() returned %d items after Clear(), want 0", len(items))
	}
}

// TestGetStats verifies statistics tracking
func TestGetStats(t *testing.T) {
	cache := New(10, time.Hour)

	// Add items
	cache.Add(createTestItem("guid1", "Item 1"))
	cache.Add(createTestItem("guid2", "Item 2"))
	cache.Add(createTestItem("guid1", "Duplicate")) // Should not increment

	// Perform gets
	cache.Get("guid1") // Hit
	cache.Get("guid2") // Hit
	cache.Get("guid3") // Miss

	stats := cache.GetStats()

	if stats.TotalAdded != 2 {
		t.Errorf("TotalAdded = %d, want 2", stats.TotalAdded)
	}

	if stats.TotalHits != 2 {
		t.Errorf("TotalHits = %d, want 2", stats.TotalHits)
	}

	if stats.TotalMisses != 1 {
		t.Errorf("TotalMisses = %d, want 1", stats.TotalMisses)
	}

	if stats.LastUpdate.IsZero() {
		t.Error("LastUpdate is zero, should be set")
	}
}

// TestConcurrency_AddAndGet verifies thread-safety of concurrent Add/Get
func TestConcurrency_AddAndGet(t *testing.T) {
	cache := New(1000, time.Hour)
	numGoroutines := 50
	itemsPerGoroutine := 20

	var wg sync.WaitGroup
	wg.Add(numGoroutines * 2) // Adders and getters

	// Concurrent adds
	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			defer wg.Done()
			for j := 0; j < itemsPerGoroutine; j++ {
				guid := "guid-" + string(rune(id*itemsPerGoroutine+j))
				item := createTestItem(guid, "Item")
				cache.Add(item)
			}
		}(i)
	}

	// Concurrent gets
	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			defer wg.Done()
			for j := 0; j < itemsPerGoroutine; j++ {
				guid := "guid-" + string(rune(id*itemsPerGoroutine+j))
				cache.Get(guid)
			}
		}(i)
	}

	wg.Wait()

	// Verify cache is in a consistent state
	size := cache.Size()
	if size > 1000 || size < 0 {
		t.Errorf("Size() = %d, expected between 0 and 1000", size)
	}

	stats := cache.GetStats()
	if stats.TotalAdded < 0 || stats.TotalHits < 0 || stats.TotalMisses < 0 {
		t.Error("Stats contain negative values after concurrent operations")
	}
}

// TestConcurrency_GetAll verifies thread-safety of concurrent GetAll
func TestConcurrency_GetAll(t *testing.T) {
	cache := New(100, time.Hour)

	// Pre-populate cache
	for i := 0; i < 50; i++ {
		cache.Add(createTestItem("guid"+string(rune(i)), "Item"))
	}

	var wg sync.WaitGroup
	numGoroutines := 20
	wg.Add(numGoroutines)

	// Concurrent GetAll calls
	for i := 0; i < numGoroutines; i++ {
		go func() {
			defer wg.Done()
			items := cache.GetAll()
			if items == nil {
				t.Error("GetAll() returned nil")
			}
		}()
	}

	wg.Wait()
}

// TestConcurrency_PruneAndAdd verifies thread-safety of concurrent Prune/Add
func TestConcurrency_PruneAndAdd(t *testing.T) {
	cache := New(100, 100*time.Millisecond)

	var wg sync.WaitGroup
	wg.Add(2)

	// Concurrent adds
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			item := createTestItem("guid"+string(rune(i)), "Item")
			cache.Add(item)
			time.Sleep(5 * time.Millisecond)
		}
	}()

	// Concurrent prunes
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			cache.Prune()
			time.Sleep(15 * time.Millisecond)
		}
	}()

	wg.Wait()

	// Cache should be in a consistent state
	size := cache.Size()
	if size < 0 || size > 100 {
		t.Errorf("Size() = %d, expected between 0 and 100", size)
	}
}

// TestConcurrency_MixedOperations verifies thread-safety with all operations
func TestConcurrency_MixedOperations(t *testing.T) {
	cache := New(200, time.Hour)

	var wg sync.WaitGroup
	operations := 5
	wg.Add(operations)

	// Concurrent adds
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			cache.Add(createTestItem("add-"+string(rune(i)), "Item"))
		}
	}()

	// Concurrent gets
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			cache.Get("add-" + string(rune(i)))
		}
	}()

	// Concurrent GetAll
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			cache.GetAll()
		}
	}()

	// Concurrent Size calls
	go func() {
		defer wg.Done()
		for i := 0; i < 30; i++ {
			cache.Size()
		}
	}()

	// Concurrent GetStats
	go func() {
		defer wg.Done()
		for i := 0; i < 30; i++ {
			cache.GetStats()
		}
	}()

	wg.Wait()

	// Verify cache is consistent
	size := cache.Size()
	if size < 0 || size > 200 {
		t.Errorf("Size() = %d, expected between 0 and 200", size)
	}
}

// Benchmark tests
func BenchmarkAdd(b *testing.B) {
	cache := New(10000, time.Hour)
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		item := createTestItem("guid"+string(rune(i)), "Item")
		cache.Add(item)
	}
}

func BenchmarkGet(b *testing.B) {
	cache := New(10000, time.Hour)

	// Pre-populate
	for i := 0; i < 1000; i++ {
		cache.Add(createTestItem("guid"+string(rune(i)), "Item"))
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		cache.Get("guid" + string(rune(i%1000)))
	}
}

func BenchmarkGetAll(b *testing.B) {
	cache := New(10000, time.Hour)

	// Pre-populate
	for i := 0; i < 1000; i++ {
		cache.Add(createTestItem("guid"+string(rune(i)), "Item"))
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		cache.GetAll()
	}
}

func BenchmarkConcurrentAdd(b *testing.B) {
	cache := New(10000, time.Hour)

	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			item := createTestItem("guid"+string(rune(i)), "Item")
			cache.Add(item)
			i++
		}
	})
}

func BenchmarkConcurrentGet(b *testing.B) {
	cache := New(10000, time.Hour)

	// Pre-populate
	for i := 0; i < 1000; i++ {
		cache.Add(createTestItem("guid"+string(rune(i)), "Item"))
	}

	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			cache.Get("guid" + string(rune(i%1000)))
			i++
		}
	})
}
