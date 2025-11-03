package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yourusername/torrent-rss/internal/cache"
	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/models"
)

// mockScraper is a mock implementation of models.Scraper for testing
type mockScraper struct {
	scrapeFunc func(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error)
	callCount  atomic.Int32
}

func (m *mockScraper) Scrape(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error) {
	m.callCount.Add(1)
	if m.scrapeFunc != nil {
		return m.scrapeFunc(ctx, site)
	}
	return []models.TorrentItem{}, nil
}

// TestNew tests the orchestrator constructor
func TestNew(t *testing.T) {
	scraper := &mockScraper{}
	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{
		Scraping: config.ScrapingConfig{
			ConcurrentScrapers: 3,
		},
	}
	logger := logrus.New()

	orch := New(scraper, testCache, cfg, logger)

	if orch == nil {
		t.Fatal("New() returned nil")
	}

	if orch.scraper != scraper {
		t.Error("Scraper not set correctly")
	}

	if orch.cache != testCache {
		t.Error("Cache not set correctly")
	}

	if orch.config != cfg {
		t.Error("Config not set correctly")
	}

	if orch.logger != logger {
		t.Error("Logger not set correctly")
	}
}

// TestNewWithNilLogger tests that nil logger is handled
func TestNewWithNilLogger(t *testing.T) {
	scraper := &mockScraper{}
	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{}

	orch := New(scraper, testCache, cfg, nil)

	if orch.logger == nil {
		t.Error("Logger should be created when nil is passed")
	}
}

// TestRunNoEnabledSites tests running with no enabled sites
func TestRunNoEnabledSites(t *testing.T) {
	scraper := &mockScraper{}
	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{
		Sites: []config.SiteConfig{
			{Name: "Site1", Enabled: false},
			{Name: "Site2", Enabled: false},
		},
		Scraping: config.ScrapingConfig{
			ConcurrentScrapers: 3,
		},
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	orch := New(scraper, testCache, cfg, logger)

	result, err := orch.Run(context.Background())

	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	if result.TotalSites != 0 {
		t.Errorf("Expected 0 total sites, got %d", result.TotalSites)
	}

	if scraper.callCount.Load() != 0 {
		t.Errorf("Scraper should not have been called, but was called %d times", scraper.callCount.Load())
	}
}

// TestRunSingleSite tests running with a single site
func TestRunSingleSite(t *testing.T) {
	scraper := &mockScraper{
		scrapeFunc: func(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error) {
			return []models.TorrentItem{
				{
					Title: "Test Torrent",
					Link:  "http://example.com",
					GUID:  "test-guid",
				},
			}, nil
		},
	}

	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{
		Sites: []config.SiteConfig{
			{Name: "Site1", Enabled: true},
		},
		Scraping: config.ScrapingConfig{
			ConcurrentScrapers: 3,
		},
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	orch := New(scraper, testCache, cfg, logger)

	result, err := orch.Run(context.Background())

	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	if result.TotalSites != 1 {
		t.Errorf("Expected 1 total site, got %d", result.TotalSites)
	}

	if result.SuccessfulSites != 1 {
		t.Errorf("Expected 1 successful site, got %d", result.SuccessfulSites)
	}

	if result.TotalItemsFound != 1 {
		t.Errorf("Expected 1 item found, got %d", result.TotalItemsFound)
	}

	if result.NewItemsAdded != 1 {
		t.Errorf("Expected 1 item added, got %d", result.NewItemsAdded)
	}

	if len(result.Errors) != 0 {
		t.Errorf("Expected no errors, got %d", len(result.Errors))
	}
}

// TestRunMultipleSites tests running with multiple sites
func TestRunMultipleSites(t *testing.T) {
	scraper := &mockScraper{
		scrapeFunc: func(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error) {
			// Return different items for each site
			return []models.TorrentItem{
				{
					Title: fmt.Sprintf("Torrent from %s", site.Name),
					Link:  fmt.Sprintf("http://example.com/%s", site.Name),
					GUID:  fmt.Sprintf("guid-%s", site.Name),
				},
			}, nil
		},
	}

	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{
		Sites: []config.SiteConfig{
			{Name: "Site1", Enabled: true},
			{Name: "Site2", Enabled: true},
			{Name: "Site3", Enabled: true},
		},
		Scraping: config.ScrapingConfig{
			ConcurrentScrapers: 2,
		},
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	orch := New(scraper, testCache, cfg, logger)

	result, err := orch.Run(context.Background())

	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	if result.TotalSites != 3 {
		t.Errorf("Expected 3 total sites, got %d", result.TotalSites)
	}

	if result.SuccessfulSites != 3 {
		t.Errorf("Expected 3 successful sites, got %d", result.SuccessfulSites)
	}

	if result.TotalItemsFound != 3 {
		t.Errorf("Expected 3 items found, got %d", result.TotalItemsFound)
	}

	if result.NewItemsAdded != 3 {
		t.Errorf("Expected 3 items added, got %d", result.NewItemsAdded)
	}

	if len(result.SiteResults) != 3 {
		t.Errorf("Expected 3 site results, got %d", len(result.SiteResults))
	}

	// Verify scraper was called for each site
	if scraper.callCount.Load() != 3 {
		t.Errorf("Expected scraper to be called 3 times, got %d", scraper.callCount.Load())
	}
}

// TestRunWithDuplicates tests deduplication via cache
func TestRunWithDuplicates(t *testing.T) {
	scraper := &mockScraper{
		scrapeFunc: func(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error) {
			// Return same GUID for all sites to test deduplication
			return []models.TorrentItem{
				{
					Title: fmt.Sprintf("Same Torrent from %s", site.Name),
					Link:  fmt.Sprintf("http://example.com/%s", site.Name),
					GUID:  "duplicate-guid", // Same GUID
				},
			}, nil
		},
	}

	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{
		Sites: []config.SiteConfig{
			{Name: "Site1", Enabled: true},
			{Name: "Site2", Enabled: true},
			{Name: "Site3", Enabled: true},
		},
		Scraping: config.ScrapingConfig{
			ConcurrentScrapers: 3,
		},
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	orch := New(scraper, testCache, cfg, logger)

	result, err := orch.Run(context.Background())

	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	if result.TotalItemsFound != 3 {
		t.Errorf("Expected 3 items found, got %d", result.TotalItemsFound)
	}

	// Only 1 item should be added due to deduplication
	if result.NewItemsAdded != 1 {
		t.Errorf("Expected 1 item added (due to deduplication), got %d", result.NewItemsAdded)
	}
}

// TestRunWithErrors tests error handling for individual sites
func TestRunWithErrors(t *testing.T) {
	scraper := &mockScraper{
		scrapeFunc: func(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error) {
			// Fail for Site2
			if site.Name == "Site2" {
				return nil, errors.New("scraping failed")
			}
			return []models.TorrentItem{
				{
					Title: fmt.Sprintf("Torrent from %s", site.Name),
					Link:  fmt.Sprintf("http://example.com/%s", site.Name),
					GUID:  fmt.Sprintf("guid-%s", site.Name),
				},
			}, nil
		},
	}

	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{
		Sites: []config.SiteConfig{
			{Name: "Site1", Enabled: true},
			{Name: "Site2", Enabled: true}, // This will fail
			{Name: "Site3", Enabled: true},
		},
		Scraping: config.ScrapingConfig{
			ConcurrentScrapers: 3,
		},
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	orch := New(scraper, testCache, cfg, logger)

	result, err := orch.Run(context.Background())

	// Orchestration itself should not fail
	if err != nil {
		t.Errorf("Unexpected orchestration error: %v", err)
	}

	if result.TotalSites != 3 {
		t.Errorf("Expected 3 total sites, got %d", result.TotalSites)
	}

	if result.SuccessfulSites != 2 {
		t.Errorf("Expected 2 successful sites, got %d", result.SuccessfulSites)
	}

	if result.TotalItemsFound != 2 {
		t.Errorf("Expected 2 items found (from 2 successful sites), got %d", result.TotalItemsFound)
	}

	if len(result.Errors) != 1 {
		t.Errorf("Expected 1 error, got %d", len(result.Errors))
	}

	// Check that the error is for Site2
	hasSite2Error := false
	for _, siteResult := range result.SiteResults {
		if siteResult.SiteName == "Site2" && siteResult.Error != nil {
			hasSite2Error = true
		}
	}
	if !hasSite2Error {
		t.Error("Expected error for Site2")
	}
}

// TestRunConcurrency tests that sites are scraped concurrently
func TestRunConcurrency(t *testing.T) {
	var activeScrapers atomic.Int32
	var maxConcurrent atomic.Int32

	scraper := &mockScraper{
		scrapeFunc: func(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error) {
			// Track concurrent scrapers
			current := activeScrapers.Add(1)

			// Update max if needed
			for {
				max := maxConcurrent.Load()
				if current <= max || maxConcurrent.CompareAndSwap(max, current) {
					break
				}
			}

			// Simulate work
			time.Sleep(50 * time.Millisecond)

			activeScrapers.Add(-1)

			return []models.TorrentItem{}, nil
		},
	}

	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{
		Sites: []config.SiteConfig{
			{Name: "Site1", Enabled: true},
			{Name: "Site2", Enabled: true},
			{Name: "Site3", Enabled: true},
			{Name: "Site4", Enabled: true},
		},
		Scraping: config.ScrapingConfig{
			ConcurrentScrapers: 2, // Limit to 2 concurrent
		},
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	orch := New(scraper, testCache, cfg, logger)

	_, err := orch.Run(context.Background())

	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	// Should have had at least 2 concurrent scrapers
	max := maxConcurrent.Load()
	if max < 2 {
		t.Errorf("Expected at least 2 concurrent scrapers, got %d", max)
	}

	// Should not exceed the limit of 2
	if max > 2 {
		t.Errorf("Expected max 2 concurrent scrapers, got %d", max)
	}
}

// TestRunContextCancellation tests graceful shutdown
func TestRunContextCancellation(t *testing.T) {
	scraper := &mockScraper{
		scrapeFunc: func(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error) {
			// Simulate slow scraping
			select {
			case <-time.After(2 * time.Second):
				return []models.TorrentItem{}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	}

	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{
		Sites: []config.SiteConfig{
			{Name: "Site1", Enabled: true},
			{Name: "Site2", Enabled: true},
		},
		Scraping: config.ScrapingConfig{
			ConcurrentScrapers: 2,
		},
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	orch := New(scraper, testCache, cfg, logger)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	result, err := orch.Run(ctx)
	duration := time.Since(start)

	// Should complete quickly (not wait for full 2 seconds)
	if duration > 500*time.Millisecond {
		t.Errorf("Run took too long: %v", duration)
	}

	// Should not return orchestration error
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	// Some sites might have errored due to cancellation
	t.Logf("Completed with %d successful sites out of %d", result.SuccessfulSites, result.TotalSites)
}

// TestGetCacheStats tests cache statistics retrieval
func TestGetCacheStats(t *testing.T) {
	scraper := &mockScraper{}
	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{}
	logger := logrus.New()

	orch := New(scraper, testCache, cfg, logger)

	stats := orch.GetCacheStats()

	// Should return cache stats
	if stats.TotalItems != 0 {
		t.Errorf("Expected 0 items initially, got %d", stats.TotalItems)
	}
}

// TestRunMeasuresDuration tests that duration is measured
func TestRunMeasuresDuration(t *testing.T) {
	scraper := &mockScraper{
		scrapeFunc: func(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error) {
			time.Sleep(100 * time.Millisecond)
			return []models.TorrentItem{}, nil
		},
	}

	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{
		Sites: []config.SiteConfig{
			{Name: "Site1", Enabled: true},
		},
		Scraping: config.ScrapingConfig{
			ConcurrentScrapers: 1,
		},
	}
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	orch := New(scraper, testCache, cfg, logger)

	result, err := orch.Run(context.Background())

	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	if result.Duration < 100*time.Millisecond {
		t.Errorf("Duration too short: %v", result.Duration)
	}

	if result.Duration > 500*time.Millisecond {
		t.Errorf("Duration too long: %v", result.Duration)
	}

	// Site results should also have duration
	if len(result.SiteResults) > 0 {
		if result.SiteResults[0].Duration < 100*time.Millisecond {
			t.Errorf("Site duration too short: %v", result.SiteResults[0].Duration)
		}
	}
}

// TestGetEnabledSites tests the getEnabledSites helper
func TestGetEnabledSites(t *testing.T) {
	scraper := &mockScraper{}
	testCache := cache.New(100, 24*time.Hour)
	cfg := &config.Config{
		Sites: []config.SiteConfig{
			{Name: "Site1", Enabled: true},
			{Name: "Site2", Enabled: false},
			{Name: "Site3", Enabled: true},
			{Name: "Site4", Enabled: false},
		},
	}
	logger := logrus.New()

	orch := New(scraper, testCache, cfg, logger)

	enabled := orch.getEnabledSites()

	if len(enabled) != 2 {
		t.Errorf("Expected 2 enabled sites, got %d", len(enabled))
	}

	// Check names
	if enabled[0].Name != "Site1" || enabled[1].Name != "Site3" {
		t.Error("Enabled sites have wrong names")
	}
}
