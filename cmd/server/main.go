package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yourusername/torrent-rss/internal/cache"
	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/orchestrator"
	"github.com/yourusername/torrent-rss/internal/rss"
	"github.com/yourusername/torrent-rss/internal/scheduler"
	"github.com/yourusername/torrent-rss/internal/scraper"
	"github.com/yourusername/torrent-rss/internal/server"
)

func main() {
	// Parse command line flags
	configPath := flag.String("config", "configs/config.yaml", "Path to configuration file")
	flag.Parse()

	// Initialize logger
	logger := logrus.New()
	logger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})
	logger.SetLevel(logrus.InfoLevel)

	// Load configuration
	logger.WithField("path", *configPath).Info("Loading configuration")
	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		logger.WithError(err).Fatal("Failed to load configuration")
	}

	// Configure logger based on config
	configureLogger(logger, cfg.Logging)

	logger.Info("Configuration loaded successfully")
	if cfg.Server.Debug {
		logger.SetLevel(logrus.DebugLevel)
		logger.Debug("Debug mode enabled")
	}

	// Create cache
	logger.Info("Initializing cache")
	torrentCache := cache.New(
		cfg.Scraping.MaxResults,
		time.Duration(cfg.Scraping.CacheExpirationHours)*time.Hour,
	)

	// Create scraper
	logger.Info("Initializing scraper")
	scrapingEngine := scraper.New(&cfg.Scraping, logger)

	// Create orchestrator
	logger.Info("Initializing orchestrator")
	orch := orchestrator.New(scrapingEngine, torrentCache, cfg, logger)

	// Create scheduler for periodic scraping
	scrapeInterval := time.Duration(cfg.Scraping.IntervalMinutes) * time.Minute
	logger.WithField("interval", scrapeInterval).Info("Initializing scheduler")

	scrapeTask := func(ctx context.Context) error {
		logger.Info("Running scheduled scrape")
		result, err := orch.Run(ctx)
		if err != nil {
			return err
		}

		logger.WithFields(logrus.Fields{
			"total_sites":       result.TotalSites,
			"successful_sites":  result.SuccessfulSites,
			"total_items_found": result.TotalItemsFound,
			"new_items_added":   result.NewItemsAdded,
			"errors":            len(result.Errors),
		}).Info("Scheduled scrape completed")

		return nil
	}

	sched := scheduler.New(scrapeInterval, scrapeTask, logger)

	// Create RSS generator
	logger.Info("Initializing RSS generator")
	rssGen := rss.New(&cfg.RSS)

	// Create server
	logger.WithFields(logrus.Fields{
		"port": cfg.Server.Port,
	}).Info("Creating HTTP server")
	srv := server.New(&cfg.Server, torrentCache, rssGen, logger)

	// Setup context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Setup signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Start scheduler in goroutine
	logger.Info("Starting scheduler")
	go func() {
		if err := sched.Start(ctx); err != nil && err != context.Canceled {
			logger.WithError(err).Error("Scheduler error")
		}
	}()

	// Start server in goroutine
	logger.Info("Starting HTTP server")
	errChan := make(chan error, 1)
	go func() {
		if err := srv.Start(ctx); err != nil {
			errChan <- err
		}
	}()

	logger.Info("Application started successfully")

	// Wait for shutdown signal or error
	select {
	case sig := <-sigChan:
		logger.WithField("signal", sig).Info("Received shutdown signal")
		cancel()
		// Give components time to shutdown gracefully
		time.Sleep(2 * time.Second)
	case err := <-errChan:
		logger.WithError(err).Fatal("Server error")
	}

	logger.Info("Application stopped")
}

// configureLogger sets up the logger based on configuration
func configureLogger(logger *logrus.Logger, cfg config.LoggingConfig) {
	// Set log level
	switch cfg.Level {
	case "debug":
		logger.SetLevel(logrus.DebugLevel)
	case "info":
		logger.SetLevel(logrus.InfoLevel)
	case "warn":
		logger.SetLevel(logrus.WarnLevel)
	case "error":
		logger.SetLevel(logrus.ErrorLevel)
	default:
		logger.SetLevel(logrus.InfoLevel)
	}

	// Set log format
	if cfg.Format == "json" {
		logger.SetFormatter(&logrus.JSONFormatter{})
	} else {
		logger.SetFormatter(&logrus.TextFormatter{
			FullTimestamp: true,
		})
	}

	// Set log output
	if cfg.Output == "file" && cfg.File != "" {
		file, err := os.OpenFile(cfg.File, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			logger.WithError(err).Warn("Failed to open log file, using stdout")
			logger.SetOutput(os.Stdout)
		} else {
			logger.SetOutput(file)
		}
	} else {
		logger.SetOutput(os.Stdout)
	}
}
