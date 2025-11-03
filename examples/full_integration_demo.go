package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yourusername/torrent-rss/internal/cache"
	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/models"
	"github.com/yourusername/torrent-rss/internal/orchestrator"
	"github.com/yourusername/torrent-rss/internal/rss"
	"github.com/yourusername/torrent-rss/internal/scheduler"
	"github.com/yourusername/torrent-rss/internal/server"
)

// This example demonstrates the complete end-to-end integration of all components:
// 1. Scheduler - Runs tasks periodically
// 2. Orchestrator - Coordinates scraping from multiple sites
// 3. Cache - Stores and deduplicates items
// 4. RSS Generator - Creates feeds
// 5. HTTP Server - Serves feeds and statistics

// mockScraper is a simple mock scraper for demonstration
type mockScraper struct {
	logger *logrus.Logger
}

func (m *mockScraper) Scrape(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error) {
	m.logger.WithField("site", site.Name).Info("Mock scraping site")

	// Simulate some work
	time.Sleep(100 * time.Millisecond)

	// Return mock torrent items
	now := time.Now()
	return []models.TorrentItem{
		{
			Title:     fmt.Sprintf("Mock Torrent from %s #1", site.Name),
			Link:      fmt.Sprintf("http://example.com/%s/1", site.Name),
			MagnetURL: fmt.Sprintf("magnet:?xt=urn:btih:%s-1", site.Name),
			Site:      site.Name,
			PubDate:   now,
			GUID:      fmt.Sprintf("%s-guid-1-%d", site.Name, now.Unix()),
			Size:      "1.5 GB",
			Seeders:   100,
			Leechers:  50,
		},
		{
			Title:     fmt.Sprintf("Mock Torrent from %s #2", site.Name),
			Link:      fmt.Sprintf("http://example.com/%s/2", site.Name),
			MagnetURL: fmt.Sprintf("magnet:?xt=urn:btih:%s-2", site.Name),
			Site:      site.Name,
			PubDate:   now.Add(-1 * time.Hour),
			GUID:      fmt.Sprintf("%s-guid-2-%d", site.Name, now.Unix()),
			Size:      "2.0 GB",
			Seeders:   200,
			Leechers:  75,
		},
	}, nil
}

func main() {
	// Create logger
	logger := logrus.New()
	logger.SetLevel(logrus.InfoLevel)
	logger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})

	logger.Info("=== Full Integration Demo ===")

	// 1. Create configuration
	logger.Info("Creating configuration")
	cfg := &config.Config{
		Server: config.ServerConfig{
			Port:         8080,
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
			Debug:        false,
		},
		Scraping: config.ScrapingConfig{
			IntervalMinutes:      1, // Short interval for demo
			TimeoutSeconds:       15,
			UserAgent:            "Demo/1.0",
			MaxResults:           100,
			CacheExpirationHours: 48,
			ConcurrentScrapers:   2,
		},
		RSS: config.RSSConfig{
			Title:       "Demo Torrent Feed",
			Description: "Full integration demonstration",
			Link:        "http://localhost:8080",
			MaxItems:    50,
		},
		Sites: []config.SiteConfig{
			{
				Name:    "DemoSite1",
				Enabled: true,
			},
			{
				Name:    "DemoSite2",
				Enabled: true,
			},
			{
				Name:    "DemoSite3",
				Enabled: true,
			},
		},
	}

	// 2. Create cache
	logger.Info("Creating cache")
	torrentCache := cache.New(
		cfg.Scraping.MaxResults,
		time.Duration(cfg.Scraping.CacheExpirationHours)*time.Hour,
	)

	// 3. Create mock scraper
	logger.Info("Creating scraper")
	mockScr := &mockScraper{logger: logger}

	// 4. Create orchestrator
	logger.Info("Creating orchestrator")
	orch := orchestrator.New(mockScr, torrentCache, cfg, logger)

	// 5. Create scheduler with orchestrator task
	logger.WithField("interval", "1 minute").Info("Creating scheduler")
	scrapeTask := func(ctx context.Context) error {
		logger.Info("=== Running scheduled scrape ===")
		result, err := orch.Run(ctx)
		if err != nil {
			return err
		}

		logger.WithFields(logrus.Fields{
			"total_sites":       result.TotalSites,
			"successful_sites":  result.SuccessfulSites,
			"total_items_found": result.TotalItemsFound,
			"new_items_added":   result.NewItemsAdded,
			"duration":          result.Duration,
			"errors":            len(result.Errors),
		}).Info("Scheduled scrape completed")

		// Show per-site results
		for _, siteResult := range result.SiteResults {
			logger.WithFields(logrus.Fields{
				"site":        siteResult.SiteName,
				"items_found": siteResult.ItemsFound,
				"items_added": siteResult.ItemsAdded,
				"duration":    siteResult.Duration,
			}).Info("Site result")
		}

		return nil
	}

	sched := scheduler.New(1*time.Minute, scrapeTask, logger)

	// 6. Create RSS generator
	logger.Info("Creating RSS generator")
	rssGen := rss.New(&cfg.RSS)

	// 7. Create HTTP server
	logger.WithFields(logrus.Fields{
		"port": cfg.Server.Port,
	}).Info("Creating HTTP server")
	srv := server.New(&cfg.Server, torrentCache, rssGen, logger)

	// 8. Setup context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 9. Setup signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// 10. Start scheduler
	logger.Info("Starting scheduler")
	go func() {
		if err := sched.Start(ctx); err != nil && err != context.Canceled {
			logger.WithError(err).Error("Scheduler error")
		}
	}()

	// Wait for first scrape to complete
	time.Sleep(2 * time.Second)

	// 11. Display initial statistics
	stats := orch.GetCacheStats()
	logger.WithFields(logrus.Fields{
		"total_items": stats.TotalItems,
		"total_added": stats.TotalAdded,
	}).Info("Initial cache statistics")

	// 12. Start HTTP server
	logger.Info("Starting HTTP server")
	go func() {
		if err := srv.Start(ctx); err != nil && err != context.Canceled {
			logger.WithError(err).Error("Server error")
		}
	}()

	// 13. Print access information
	logger.Info("\n=== Application Started Successfully ===")
	logger.Info("Available endpoints:")
	logger.Info("  - GET http://localhost:8080/health - Health check")
	logger.Info("  - GET http://localhost:8080/rss    - RSS feed")
	logger.Info("  - GET http://localhost:8080/stats  - Statistics")
	logger.Info("\nThe scheduler will scrape every 1 minute")
	logger.Info("Press Ctrl+C to stop\n")

	// 14. Wait for shutdown signal
	sig := <-sigChan
	logger.WithField("signal", sig).Info("Received shutdown signal")

	// 15. Graceful shutdown
	logger.Info("Shutting down...")
	cancel()

	// Give components time to shutdown
	time.Sleep(2 * time.Second)

	// 16. Final statistics
	finalStats := orch.GetCacheStats()
	logger.WithFields(logrus.Fields{
		"total_items":  finalStats.TotalItems,
		"total_added":  finalStats.TotalAdded,
		"total_hits":   finalStats.TotalHits,
		"total_misses": finalStats.TotalMisses,
	}).Info("Final statistics")

	// Get scheduler stats
	schedStats := sched.GetStats()
	logger.WithFields(logrus.Fields{
		"total_runs":   schedStats.TotalRuns,
		"total_errors": schedStats.TotalErrors,
		"last_run":     schedStats.LastRun,
	}).Info("Scheduler statistics")

	logger.Info("Application stopped")
}
