package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yourusername/torrent-rss/internal/cache"
	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/models"
	"github.com/yourusername/torrent-rss/internal/rss"
	"github.com/yourusername/torrent-rss/internal/server"
)

// This example demonstrates the complete RSS feed generation and server integration.
// It shows how to:
// 1. Create and configure a cache
// 2. Create an RSS feed generator
// 3. Set up an HTTP server with /rss and /stats endpoints
// 4. Add torrent items to the cache
// 5. Serve RSS feeds via HTTP

func main() {
	// Create logger
	logger := logrus.New()
	logger.SetLevel(logrus.InfoLevel)
	logger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})

	logger.Info("=== RSS Server Demo ===")

	// 1. Create cache configuration
	logger.Info("Creating cache...")
	torrentCache := cache.New(
		100,            // Max 100 items
		48*time.Hour,   // Items expire after 48 hours
	)

	// 2. Create RSS generator configuration
	logger.Info("Creating RSS generator...")
	rssCfg := &config.RSSConfig{
		Title:       "Demo Torrent Feed",
		Description: "Example RSS feed showing torrent items from cache",
		Link:        "http://localhost:8080",
		MaxItems:    50,
	}
	rssGen := rss.New(rssCfg)

	// 3. Create server configuration
	logger.Info("Creating HTTP server...")
	serverCfg := &config.ServerConfig{
		Port:         8080,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		Debug:        false,
	}

	// 4. Create server with cache and RSS generator
	srv := server.New(serverCfg, torrentCache, rssGen, logger)

	// 5. Add some example torrent items to the cache
	logger.Info("Adding example torrent items...")
	exampleItems := []*models.TorrentItem{
		{
			Title:       "Ubuntu 24.04 LTS Desktop (amd64)",
			Link:        "https://releases.ubuntu.com/24.04/",
			MagnetURL:   "magnet:?xt=urn:btih:abc123def456&dn=ubuntu-24.04-desktop-amd64.iso",
			Site:        "Ubuntu Releases",
			PubDate:     time.Now().Add(-2 * time.Hour),
			Description: "Official Ubuntu 24.04 LTS Desktop ISO",
			GUID:        "abc123def456",
			Size:        "3.8 GB",
			Seeders:     542,
			Leechers:    89,
		},
		{
			Title:       "Debian 12.5 'Bookworm' netinst",
			Link:        "https://www.debian.org/releases/bookworm/",
			MagnetURL:   "magnet:?xt=urn:btih:789xyz012abc&dn=debian-12.5.0-amd64-netinst.iso",
			Site:        "Debian",
			PubDate:     time.Now().Add(-5 * time.Hour),
			Description: "Debian 12.5 network installer",
			GUID:        "789xyz012abc",
			Size:        "654 MB",
			Seeders:     328,
			Leechers:    45,
		},
		{
			Title:       "Fedora 40 Workstation x86_64",
			Link:        "https://getfedora.org/",
			MagnetURL:   "magnet:?xt=urn:btih:fedora40xyz&dn=Fedora-Workstation-40.iso",
			Site:        "Fedora Project",
			PubDate:     time.Now().Add(-24 * time.Hour),
			Description: "Fedora 40 Workstation Live ISO",
			GUID:        "fedora40xyz",
			Size:        "2.1 GB",
			Seeders:     215,
			Leechers:    67,
		},
		{
			Title:       "Arch Linux 2024.10.01",
			Link:        "https://archlinux.org/download/",
			MagnetURL:   "magnet:?xt=urn:btih:arch2024oct&dn=archlinux-2024.10.01-x86_64.iso",
			Site:        "Arch Linux",
			PubDate:     time.Now().Add(-3 * time.Hour),
			Description: "Arch Linux installation medium",
			GUID:        "arch2024oct",
			Size:        "892 MB",
			Seeders:     441,
			Leechers:    102,
		},
	}

	for _, item := range exampleItems {
		if torrentCache.Add(item) {
			logger.WithFields(logrus.Fields{
				"title": item.Title,
				"site":  item.Site,
			}).Info("Added item to cache")
		}
	}

	// 6. Generate and display RSS feed sample
	logger.Info("\n=== Sample RSS Feed Output ===")
	feed, err := rssGen.Generate(torrentCache.GetAll())
	if err != nil {
		log.Fatalf("Failed to generate RSS feed: %v", err)
	}

	// Display first 500 characters of feed
	feedPreview := feed
	if len(feed) > 500 {
		feedPreview = feed[:500] + "..."
	}
	fmt.Println(feedPreview)

	// 7. Display statistics
	logger.Info("\n=== Cache Statistics ===")
	stats := torrentCache.GetStats()
	logger.WithFields(logrus.Fields{
		"total_items": stats.TotalItems,
		"total_added": stats.TotalAdded,
		"created_at":  stats.CreatedAt.Format(time.RFC3339),
	}).Info("Cache stats")

	feedStats := rssGen.GetStats(torrentCache.GetAll())
	logger.WithFields(logrus.Fields{
		"total_items":   feedStats.TotalItems,
		"items_in_feed": feedStats.ItemsInFeed,
		"newest_date":   feedStats.NewestItemDate.Format(time.RFC3339),
		"oldest_date":   feedStats.OldestItemDate.Format(time.RFC3339),
	}).Info("Feed stats")

	// 8. Start HTTP server
	logger.Info("\n=== Starting HTTP Server ===")
	logger.WithFields(logrus.Fields{
		"port": serverCfg.Port,
	}).Info("Server starting...")
	logger.Info("Available endpoints:")
	logger.Info("  - GET http://localhost:8080/health - Health check")
	logger.Info("  - GET http://localhost:8080/rss    - RSS feed")
	logger.Info("  - GET http://localhost:8080/stats  - Statistics")
	logger.Info("\nPress Ctrl+C to stop the server")

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Start server in goroutine
	errChan := make(chan error, 1)
	go func() {
		if err := srv.Start(ctx); err != nil {
			errChan <- err
		}
	}()

	// Wait for shutdown signal or error
	select {
	case err := <-errChan:
		logger.WithError(err).Error("Server error")
		os.Exit(1)
	case sig := <-sigChan:
		logger.WithField("signal", sig).Info("Received shutdown signal")
		cancel()
		// Give server time to shutdown gracefully
		time.Sleep(2 * time.Second)
		logger.Info("Server stopped")
	}
}
