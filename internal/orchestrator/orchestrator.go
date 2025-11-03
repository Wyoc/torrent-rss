package orchestrator

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/models"
)

// Orchestrator coordinates scraping from multiple torrent sites concurrently.
// It manages concurrent execution, result aggregation, and cache updates.
type Orchestrator struct {
	scraper models.Scraper
	cache   models.Cache
	config  *config.Config
	logger  *logrus.Logger
}

// Result contains the aggregated results from scraping all sites
type Result struct {
	// TotalSites is the number of sites that were attempted
	TotalSites int

	// SuccessfulSites is the number of sites that scraped successfully
	SuccessfulSites int

	// TotalItemsFound is the total number of items scraped from all sites
	TotalItemsFound int

	// NewItemsAdded is the number of new items added to cache (excluding duplicates)
	NewItemsAdded int

	// SiteResults contains per-site results
	SiteResults []SiteResult

	// Duration is how long the orchestration took
	Duration time.Duration

	// Errors contains any errors that occurred during orchestration
	Errors []error
}

// SiteResult contains the result from scraping a single site
type SiteResult struct {
	SiteName    string
	ItemsFound  int
	ItemsAdded  int
	Duration    time.Duration
	Error       error
}

// New creates a new Orchestrator.
//
// Parameters:
//   - scraper: Scraper implementation for fetching torrents
//   - cache: Cache for storing and deduplicating items
//   - cfg: Application configuration
//   - logger: Logger for orchestrator operations
//
// Returns:
//   - Configured Orchestrator instance
func New(scraper models.Scraper, cache models.Cache, cfg *config.Config, logger *logrus.Logger) *Orchestrator {
	if logger == nil {
		logger = logrus.New()
	}

	return &Orchestrator{
		scraper: scraper,
		cache:   cache,
		config:  cfg,
		logger:  logger,
	}
}

// Run executes scraping for all enabled sites concurrently.
// It respects the configured concurrency limit and aggregates results.
//
// Parameters:
//   - ctx: Context for cancellation
//
// Returns:
//   - Result with aggregated statistics
//   - Error only if orchestration itself fails (individual site errors are in Result)
//
// Thread-safe: Safe for concurrent use via cache thread-safety
func (o *Orchestrator) Run(ctx context.Context) (*Result, error) {
	startTime := time.Now()

	o.logger.Info("Orchestrator run starting")

	// Get enabled sites
	enabledSites := o.getEnabledSites()
	if len(enabledSites) == 0 {
		o.logger.Warn("No enabled sites to scrape")
		return &Result{
			TotalSites: 0,
			Duration:   time.Since(startTime),
		}, nil
	}

	o.logger.WithField("site_count", len(enabledSites)).Info("Scraping enabled sites")

	// Create channels for work distribution
	siteChan := make(chan config.SiteConfig, len(enabledSites))
	resultChan := make(chan SiteResult, len(enabledSites))

	// Determine number of workers
	maxWorkers := o.config.Scraping.ConcurrentScrapers
	if maxWorkers <= 0 {
		maxWorkers = 3 // Default
	}
	if maxWorkers > len(enabledSites) {
		maxWorkers = len(enabledSites)
	}

	o.logger.WithFields(logrus.Fields{
		"max_workers": maxWorkers,
		"sites":       len(enabledSites),
	}).Debug("Starting worker pool")

	// Start workers
	var wg sync.WaitGroup
	for i := 0; i < maxWorkers; i++ {
		wg.Add(1)
		go o.worker(ctx, i+1, siteChan, resultChan, &wg)
	}

	// Send sites to workers
	for _, site := range enabledSites {
		siteChan <- site
	}
	close(siteChan)

	// Wait for all workers to finish
	go func() {
		wg.Wait()
		close(resultChan)
	}()

	// Collect results
	result := &Result{
		TotalSites:  len(enabledSites),
		SiteResults: make([]SiteResult, 0, len(enabledSites)),
	}

	for siteResult := range resultChan {
		result.SiteResults = append(result.SiteResults, siteResult)
		result.TotalItemsFound += siteResult.ItemsFound
		result.NewItemsAdded += siteResult.ItemsAdded

		if siteResult.Error == nil {
			result.SuccessfulSites++
		} else {
			result.Errors = append(result.Errors, fmt.Errorf("%s: %w", siteResult.SiteName, siteResult.Error))
		}
	}

	result.Duration = time.Since(startTime)

	// Log summary
	o.logger.WithFields(logrus.Fields{
		"total_sites":       result.TotalSites,
		"successful_sites":  result.SuccessfulSites,
		"total_items_found": result.TotalItemsFound,
		"new_items_added":   result.NewItemsAdded,
		"duration_seconds":  result.Duration.Seconds(),
		"errors":            len(result.Errors),
	}).Info("Orchestrator run completed")

	// Prune expired items from cache
	pruned := o.cache.Prune()
	if pruned > 0 {
		o.logger.WithField("items_pruned", pruned).Debug("Pruned expired items from cache")
	}

	return result, nil
}

// worker processes sites from the site channel
func (o *Orchestrator) worker(ctx context.Context, workerID int, siteChan <-chan config.SiteConfig, resultChan chan<- SiteResult, wg *sync.WaitGroup) {
	defer wg.Done()

	for site := range siteChan {
		// Check for cancellation
		select {
		case <-ctx.Done():
			o.logger.WithField("worker_id", workerID).Info("Worker stopped due to context cancellation")
			return
		default:
		}

		result := o.scrapeSite(ctx, site, workerID)
		resultChan <- result
	}
}

// scrapeSite scrapes a single site and adds items to cache
func (o *Orchestrator) scrapeSite(ctx context.Context, site config.SiteConfig, workerID int) SiteResult {
	startTime := time.Now()

	logger := o.logger.WithFields(logrus.Fields{
		"site":      site.Name,
		"worker_id": workerID,
	})

	logger.Info("Scraping site")

	// Scrape the site
	items, err := o.scraper.Scrape(ctx, site)
	if err != nil {
		logger.WithError(err).Error("Failed to scrape site")
		return SiteResult{
			SiteName: site.Name,
			Duration: time.Since(startTime),
			Error:    err,
		}
	}

	logger.WithField("items_found", len(items)).Debug("Scraping completed")

	// Add items to cache
	itemsAdded := 0
	for i := range items {
		if o.cache.Add(&items[i]) {
			itemsAdded++
		}
	}

	duration := time.Since(startTime)

	logger.WithFields(logrus.Fields{
		"items_found":   len(items),
		"items_added":   itemsAdded,
		"items_skipped": len(items) - itemsAdded,
		"duration":      duration,
	}).Info("Site scraping completed successfully")

	return SiteResult{
		SiteName:   site.Name,
		ItemsFound: len(items),
		ItemsAdded: itemsAdded,
		Duration:   duration,
		Error:      nil,
	}
}

// getEnabledSites returns all enabled sites from configuration
func (o *Orchestrator) getEnabledSites() []config.SiteConfig {
	enabled := make([]config.SiteConfig, 0, len(o.config.Sites))
	for _, site := range o.config.Sites {
		if site.Enabled {
			enabled = append(enabled, site)
		}
	}
	return enabled
}

// GetCacheStats returns current cache statistics
func (o *Orchestrator) GetCacheStats() models.CacheStats {
	return o.cache.GetStats()
}
