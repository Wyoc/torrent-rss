package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/models"
	"github.com/yourusername/torrent-rss/internal/rss"
)

// Server represents the HTTP server for the torrent RSS service
type Server struct {
	config       *config.ServerConfig
	logger       *logrus.Logger
	httpServer   *http.Server
	mux          *http.ServeMux
	cache        models.Cache
	rssGenerator *rss.Generator
}

// New creates a new Server instance with the given configuration.
// The cache and RSS generator are required for serving RSS feeds.
//
// Parameters:
//   - cfg: Server configuration
//   - cache: Cache instance for storing torrent items
//   - rssGen: RSS generator for creating feeds
//   - logger: Logger instance
//
// Returns:
//   - Configured Server instance ready to start
func New(cfg *config.ServerConfig, cache models.Cache, rssGen *rss.Generator, logger *logrus.Logger) *Server {
	mux := http.NewServeMux()

	srv := &Server{
		config:       cfg,
		logger:       logger,
		cache:        cache,
		rssGenerator: rssGen,
		mux:          mux,
		httpServer: &http.Server{
			Addr:         fmt.Sprintf(":%d", cfg.Port),
			Handler:      mux,
			ReadTimeout:  cfg.ReadTimeout,
			WriteTimeout: cfg.WriteTimeout,
		},
	}

	// Register routes
	srv.registerRoutes()

	return srv
}

// registerRoutes sets up all HTTP routes
func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/health", s.handleHealth)
	s.mux.HandleFunc("/rss", s.handleRSS)
	s.mux.HandleFunc("/stats", s.handleStats)
}

// handleHealth handles the health check endpoint
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	response := map[string]string{
		"status": "healthy",
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(response); err != nil {
		s.logger.WithError(err).Error("Failed to encode health response")
	}
}

// handleRSS handles the RSS feed endpoint
func (s *Server) handleRSS(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get all items from cache
	items := s.cache.GetAll()

	s.logger.WithField("item_count", len(items)).Debug("Generating RSS feed")

	// Generate RSS feed
	feed, err := s.rssGenerator.Generate(items)
	if err != nil {
		s.logger.WithError(err).Error("Failed to generate RSS feed")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Set headers for RSS feed
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	// Write feed
	if _, err := w.Write([]byte(feed)); err != nil {
		s.logger.WithError(err).Error("Failed to write RSS feed response")
	}
}

// handleStats handles the statistics endpoint
func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	// Only allow GET requests
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get cache statistics
	cacheStats := s.cache.GetStats()

	// Get RSS feed statistics
	items := s.cache.GetAll()
	feedStats := s.rssGenerator.GetStats(items)

	// Build response
	response := map[string]interface{}{
		"cache": map[string]interface{}{
			"total_items":  cacheStats.TotalItems,
			"total_added":  cacheStats.TotalAdded,
			"total_hits":   cacheStats.TotalHits,
			"total_misses": cacheStats.TotalMisses,
			"total_pruned": cacheStats.TotalPruned,
			"last_update":  cacheStats.LastUpdate,
			"last_prune":   cacheStats.LastPrune,
			"created_at":   cacheStats.CreatedAt,
		},
		"feed": map[string]interface{}{
			"total_items":      feedStats.TotalItems,
			"items_in_feed":    feedStats.ItemsInFeed,
			"newest_item_date": feedStats.NewestItemDate,
			"oldest_item_date": feedStats.OldestItemDate,
		},
	}

	// Calculate hit rate if we have hits or misses
	if cacheStats.TotalHits+cacheStats.TotalMisses > 0 {
		hitRate := float64(cacheStats.TotalHits) / float64(cacheStats.TotalHits+cacheStats.TotalMisses) * 100
		response["cache"].(map[string]interface{})["hit_rate_percent"] = hitRate
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(response); err != nil {
		s.logger.WithError(err).Error("Failed to encode stats response")
	}
}

// Start starts the HTTP server with graceful shutdown support.
// It blocks until the context is cancelled or an error occurs.
func (s *Server) Start(ctx context.Context) error {
	// Channel to receive server errors
	errChan := make(chan error, 1)

	// Start server in a goroutine
	go func() {
		s.logger.WithFields(logrus.Fields{
			"port":          s.config.Port,
			"read_timeout":  s.config.ReadTimeout,
			"write_timeout": s.config.WriteTimeout,
		}).Info("Starting HTTP server")

		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- fmt.Errorf("server error: %w", err)
		}
	}()

	// Wait for context cancellation or server error
	select {
	case err := <-errChan:
		return err
	case <-ctx.Done():
		s.logger.Info("Shutdown signal received, gracefully shutting down server")

		// Create a context with timeout for shutdown
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		// Attempt graceful shutdown
		if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("server shutdown failed: %w", err)
		}

		s.logger.Info("Server shutdown completed")
		return nil
	}
}
