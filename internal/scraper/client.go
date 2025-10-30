package scraper

import (
	"context"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"time"
)

// HTTPClient handles HTTP requests with retry logic and proper timeouts.
// It is designed to be resilient to temporary failures when scraping external websites.
type HTTPClient struct {
	client    *http.Client
	userAgent string
	maxRetries int
	baseDelay time.Duration
}

// HTTPClientConfig holds configuration options for creating an HTTPClient.
type HTTPClientConfig struct {
	Timeout    time.Duration // Request timeout
	UserAgent  string        // User-Agent header value
	MaxRetries int           // Maximum number of retry attempts
	BaseDelay  time.Duration // Base delay for exponential backoff
}

// NewHTTPClient creates a new HTTPClient with the provided configuration.
// If config is nil, sensible defaults are used:
//   - Timeout: 30 seconds
//   - UserAgent: "Mozilla/5.0 (compatible; TorrentRSS/1.0)"
//   - MaxRetries: 3
//   - BaseDelay: 1 second
func NewHTTPClient(config *HTTPClientConfig) *HTTPClient {
	if config == nil {
		config = &HTTPClientConfig{
			Timeout:    30 * time.Second,
			UserAgent:  "Mozilla/5.0 (compatible; TorrentRSS/1.0)",
			MaxRetries: 3,
			BaseDelay:  1 * time.Second,
		}
	}

	// Set defaults for any unspecified fields
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}
	if config.UserAgent == "" {
		config.UserAgent = "Mozilla/5.0 (compatible; TorrentRSS/1.0)"
	}
	if config.MaxRetries == 0 {
		config.MaxRetries = 3
	}
	if config.BaseDelay == 0 {
		config.BaseDelay = 1 * time.Second
	}

	return &HTTPClient{
		client: &http.Client{
			Timeout: config.Timeout,
		},
		userAgent:  config.UserAgent,
		maxRetries: config.MaxRetries,
		baseDelay:  config.BaseDelay,
	}
}

// Fetch retrieves the content at the specified URL with automatic retry logic.
// It implements exponential backoff for retries on temporary failures.
//
// The function will retry on:
//   - Network errors
//   - 5xx server errors
//   - 429 (Too Many Requests)
//
// The function will NOT retry on:
//   - 4xx client errors (except 429)
//   - Context cancellation
//
// Returns the HTTP response or an error if all retries are exhausted.
// The caller is responsible for closing the response body.
func (c *HTTPClient) Fetch(ctx context.Context, url string) (*http.Response, error) {
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		// Check if context is cancelled before attempting
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("context cancelled: %w", ctx.Err())
		default:
		}

		// Log attempt if it's a retry
		if attempt > 0 {
			delay := c.calculateBackoff(attempt)
			log.Printf("Retry attempt %d/%d for URL %s after %v delay",
				attempt, c.maxRetries, url, delay)

			// Wait with respect to context cancellation
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return nil, fmt.Errorf("context cancelled during backoff: %w", ctx.Err())
			}
		}

		// Create request
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create request: %w", err)
		}

		// Set User-Agent header
		req.Header.Set("User-Agent", c.userAgent)

		// Perform request
		resp, err := c.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("request failed: %w", err)
			log.Printf("HTTP request error for %s: %v", url, err)
			continue // Retry on network errors
		}

		// Check status code
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			// Success
			log.Printf("Successfully fetched %s (status: %d)", url, resp.StatusCode)
			return resp, nil
		}

		// Store error information
		lastErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)

		// Determine if we should retry
		shouldRetry := c.shouldRetry(resp.StatusCode)

		// Close the response body since we're not returning it
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		if !shouldRetry {
			log.Printf("Non-retryable error for %s: %v", url, lastErr)
			return nil, lastErr
		}

		log.Printf("Retryable error for %s: %v", url, lastErr)
	}

	return nil, fmt.Errorf("max retries (%d) exceeded: %w", c.maxRetries, lastErr)
}

// shouldRetry determines if a request should be retried based on the status code.
func (c *HTTPClient) shouldRetry(statusCode int) bool {
	// Retry on server errors (5xx)
	if statusCode >= 500 && statusCode < 600 {
		return true
	}

	// Retry on rate limiting
	if statusCode == http.StatusTooManyRequests {
		return true
	}

	// Don't retry on client errors (4xx)
	return false
}

// calculateBackoff computes the delay for exponential backoff.
// The delay grows exponentially: baseDelay * 2^(attempt-1)
// For example, with baseDelay=1s: 1s, 2s, 4s, 8s, ...
func (c *HTTPClient) calculateBackoff(attempt int) time.Duration {
	// Exponential backoff: baseDelay * 2^(attempt-1)
	multiplier := math.Pow(2, float64(attempt-1))
	delay := time.Duration(float64(c.baseDelay) * multiplier)

	// Cap at 30 seconds to avoid excessively long waits
	maxDelay := 30 * time.Second
	if delay > maxDelay {
		delay = maxDelay
	}

	return delay
}
