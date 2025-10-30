package scraper

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/sirupsen/logrus"
	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/models"
)

// Scraper is the main scraping engine that coordinates HTTP fetching,
// HTML parsing, and data extraction using CSS selectors.
type Scraper struct {
	httpClient *HTTPClient
	parser     *Parser
	logger     *logrus.Logger
	config     *config.ScrapingConfig
}

// New creates a new Scraper instance with the provided configuration.
// The scraper will use the given timeout and user agent settings for all HTTP requests.
func New(cfg *config.ScrapingConfig, logger *logrus.Logger) *Scraper {
	if logger == nil {
		logger = logrus.New()
		logger.SetLevel(logrus.InfoLevel)
	}

	// Create HTTP client with scraping config
	httpClient := NewHTTPClient(&HTTPClientConfig{
		Timeout:    time.Duration(cfg.TimeoutSeconds) * time.Second,
		UserAgent:  cfg.UserAgent,
		MaxRetries: 3,
		BaseDelay:  1 * time.Second,
	})

	// Create parser
	parser := NewParser()

	return &Scraper{
		httpClient: httpClient,
		parser:     parser,
		logger:     logger,
		config:     cfg,
	}
}

// Scrape implements the models.Scraper interface.
// It fetches and parses a torrent site, extracting all matching items.
func (s *Scraper) Scrape(ctx context.Context, site config.SiteConfig) ([]models.TorrentItem, error) {
	s.logger.WithFields(logrus.Fields{
		"site": site.Name,
		"url":  site.URL,
	}).Info("Starting scrape operation")

	startTime := time.Now()

	// Fetch HTML from the site
	resp, err := s.httpClient.Fetch(ctx, site.URL)
	if err != nil {
		s.logger.WithFields(logrus.Fields{
			"site":  site.Name,
			"error": err,
		}).Error("Failed to fetch HTML")
		return nil, fmt.Errorf("failed to fetch %s: %w", site.URL, err)
	}
	defer resp.Body.Close()

	// Parse the HTML document
	doc, err := s.parser.ParseHTML(resp.Body, "")
	if err != nil {
		s.logger.WithFields(logrus.Fields{
			"site":  site.Name,
			"error": err,
		}).Error("Failed to parse HTML")
		return nil, fmt.Errorf("failed to parse HTML from %s: %w", site.URL, err)
	}

	// Find all torrent items using the main selector
	itemSelections := doc.Find(site.Selector)
	if itemSelections.Length() == 0 {
		s.logger.WithFields(logrus.Fields{
			"site":     site.Name,
			"selector": site.Selector,
		}).Warn("No items found with selector")
		return []models.TorrentItem{}, nil
	}

	s.logger.WithFields(logrus.Fields{
		"site":  site.Name,
		"count": itemSelections.Length(),
	}).Debug("Found items matching selector")

	// Extract data from each item
	var items []models.TorrentItem
	var errors []error

	itemSelections.Each(func(i int, selection *goquery.Selection) {
		// Check context cancellation
		select {
		case <-ctx.Done():
			s.logger.Warn("Scraping cancelled by context")
			return
		default:
		}

		// Create torrent item from selection
		item, err := s.createTorrentItem(selection, site)
		if err != nil {
			s.logger.WithFields(logrus.Fields{
				"site":  site.Name,
				"index": i,
				"error": err,
			}).Warn("Failed to extract torrent item")
			errors = append(errors, err)
			return
		}

		// Apply pattern matching
		if !s.matchesPatterns(item.Title, site.CompiledPatterns) {
			s.logger.WithFields(logrus.Fields{
				"site":  site.Name,
				"title": item.Title,
			}).Debug("Item does not match patterns, skipping")
			return
		}

		items = append(items, *item)
	})

	// Check if we should respect max results
	if s.config.MaxResults > 0 && len(items) > s.config.MaxResults {
		s.logger.WithFields(logrus.Fields{
			"site":        site.Name,
			"total":       len(items),
			"max_results": s.config.MaxResults,
		}).Debug("Limiting results to max_results")
		items = items[:s.config.MaxResults]
	}

	duration := time.Since(startTime)
	s.logger.WithFields(logrus.Fields{
		"site":     site.Name,
		"items":    len(items),
		"errors":   len(errors),
		"duration": duration,
	}).Info("Scrape operation completed")

	// Return partial results if we got some items but also had errors
	if len(items) > 0 && len(errors) > 0 {
		return items, fmt.Errorf("scraped %d items with %d errors", len(items), len(errors))
	}

	// If no items and we had errors, return the first error
	if len(items) == 0 && len(errors) > 0 {
		return nil, errors[0]
	}

	return items, nil
}

// createTorrentItem extracts all fields from a single torrent item selection.
func (s *Scraper) createTorrentItem(selection *goquery.Selection, site config.SiteConfig) (*models.TorrentItem, error) {
	// Extract required fields
	title := s.parser.ExtractText(selection, site.TitleSelector)
	if title == "" {
		return nil, fmt.Errorf("title not found with selector: %s", site.TitleSelector)
	}

	link := s.parser.ExtractAttr(selection, site.LinkSelector, "href")
	if link == "" {
		return nil, fmt.Errorf("link not found with selector: %s", site.LinkSelector)
	}

	// Make link absolute if it's relative
	link = s.makeAbsoluteURL(link, site.URL)

	// Extract optional magnet URL
	magnetURL := ""
	if site.MagnetSelector != "" {
		magnetURL = s.parser.ExtractAttr(selection, site.MagnetSelector, "href")
		if magnetURL != "" && !strings.HasPrefix(magnetURL, "magnet:") {
			s.logger.WithFields(logrus.Fields{
				"site":  site.Name,
				"title": title,
				"value": magnetURL,
			}).Warn("Magnet selector found non-magnet URL")
			magnetURL = ""
		}
	}

	// Extract optional date
	pubDate := time.Now()
	if site.DateSelector != "" {
		dateStr := s.parser.ExtractText(selection, site.DateSelector)
		if dateStr != "" {
			// Try to parse the date (this is simplified; real implementation might need more formats)
			parsedDate, err := s.parseDate(dateStr)
			if err == nil {
				pubDate = parsedDate
			} else {
				s.logger.WithFields(logrus.Fields{
					"site":     site.Name,
					"title":    title,
					"date_str": dateStr,
					"error":    err,
				}).Debug("Failed to parse date, using current time")
			}
		}
	}

	// Extract optional size
	size := ""
	if site.SizeSelector != "" {
		size = s.parser.ExtractText(selection, site.SizeSelector)
	}

	// Extract optional seeders
	seeders := 0
	if site.SeedersSelector != "" {
		seedersStr := s.parser.ExtractText(selection, site.SeedersSelector)
		if seedersStr != "" {
			if parsed, err := s.parseInt(seedersStr); err == nil {
				seeders = parsed
			} else {
				s.logger.WithFields(logrus.Fields{
					"site":  site.Name,
					"title": title,
					"value": seedersStr,
				}).Debug("Failed to parse seeders count")
			}
		}
	}

	// Extract optional leechers
	leechers := 0
	if site.LeechersSelector != "" {
		leechersStr := s.parser.ExtractText(selection, site.LeechersSelector)
		if leechersStr != "" {
			if parsed, err := s.parseInt(leechersStr); err == nil {
				leechers = parsed
			} else {
				s.logger.WithFields(logrus.Fields{
					"site":  site.Name,
					"title": title,
					"value": leechersStr,
				}).Debug("Failed to parse leechers count")
			}
		}
	}

	// Generate GUID
	guid := s.generateGUID(magnetURL, link)

	item := &models.TorrentItem{
		Title:       title,
		Link:        link,
		MagnetURL:   magnetURL,
		Site:        site.Name,
		PubDate:     pubDate,
		Description: fmt.Sprintf("Torrent from %s", site.Name),
		GUID:        guid,
		Size:        size,
		Seeders:     seeders,
		Leechers:    leechers,
	}

	s.logger.WithFields(logrus.Fields{
		"site":    site.Name,
		"title":   title,
		"link":    link,
		"magnet":  magnetURL != "",
		"seeders": seeders,
	}).Debug("Successfully extracted torrent item")

	return item, nil
}

// matchesPatterns checks if a title matches any of the provided regex patterns.
// Returns true if patterns is empty (match all) or if any pattern matches.
func (s *Scraper) matchesPatterns(title string, patterns []*regexp.Regexp) bool {
	// If no patterns defined, match everything
	if len(patterns) == 0 {
		return true
	}

	// Check if title matches any pattern
	for _, pattern := range patterns {
		if pattern.MatchString(title) {
			s.logger.WithFields(logrus.Fields{
				"title":   title,
				"pattern": pattern.String(),
			}).Debug("Title matched pattern")
			return true
		}
	}

	return false
}

// generateGUID creates a unique identifier for a torrent item.
// If a magnet URL is available, it extracts the info_hash from it.
// Otherwise, it generates a SHA256 hash of the link.
func (s *Scraper) generateGUID(magnetURL, link string) string {
	// If we have a magnet URL, extract the info_hash
	if magnetURL != "" {
		infoHash := s.extractInfoHash(magnetURL)
		if infoHash != "" {
			return infoHash
		}
	}

	// Fall back to hashing the link
	hash := sha256.Sum256([]byte(link))
	return hex.EncodeToString(hash[:])
}

// extractInfoHash extracts the info_hash from a magnet URL.
// Returns empty string if the hash cannot be extracted.
func (s *Scraper) extractInfoHash(magnetURL string) string {
	// Magnet URL format: magnet:?xt=urn:btih:HASH&...
	if !strings.HasPrefix(magnetURL, "magnet:") {
		return ""
	}

	// Look for xt=urn:btih: parameter
	xtIndex := strings.Index(magnetURL, "xt=urn:btih:")
	if xtIndex == -1 {
		return ""
	}

	// Extract hash after "xt=urn:btih:"
	hashStart := xtIndex + 12 // len("xt=urn:btih:")
	hashPart := magnetURL[hashStart:]

	// Find the end of the hash (ampersand or end of string)
	ampIndex := strings.Index(hashPart, "&")
	if ampIndex != -1 {
		hashPart = hashPart[:ampIndex]
	}

	return strings.ToLower(strings.TrimSpace(hashPart))
}

// makeAbsoluteURL converts a relative URL to an absolute URL using the base URL.
func (s *Scraper) makeAbsoluteURL(link, baseURL string) string {
	// If already absolute, return as-is
	if strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") {
		return link
	}

	// If it starts with //, add the scheme
	if strings.HasPrefix(link, "//") {
		if strings.HasPrefix(baseURL, "https") {
			return "https:" + link
		}
		return "http:" + link
	}

	// If it starts with /, it's root-relative
	if strings.HasPrefix(link, "/") {
		// Extract the base domain from baseURL
		schemeEnd := strings.Index(baseURL, "://")
		if schemeEnd == -1 {
			return link
		}
		scheme := baseURL[:schemeEnd]

		// Find the first / after the domain
		domainStart := schemeEnd + 3
		pathStart := strings.Index(baseURL[domainStart:], "/")
		if pathStart == -1 {
			// No path in base URL
			return scheme + "://" + baseURL[domainStart:] + link
		}

		domain := baseURL[domainStart : domainStart+pathStart]
		return scheme + "://" + domain + link
	}

	// Otherwise, it's relative to the current path
	// This is simplified; a real implementation would handle this more thoroughly
	return baseURL + "/" + link
}

// parseDate attempts to parse a date string in various common formats.
// Returns the parsed time or an error if no format matches.
func (s *Scraper) parseDate(dateStr string) (time.Time, error) {
	// Common date formats used by torrent sites
	formats := []string{
		time.RFC3339,
		time.RFC1123,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"02-01-2006 15:04:05",
		"02-01-2006 15:04",
		"02-01-2006",
		"01/02/2006 15:04:05",
		"01/02/2006 15:04",
		"01/02/2006",
		"Jan 02, 2006 15:04:05",
		"Jan 02, 2006 15:04",
		"Jan 02, 2006",
	}

	for _, format := range formats {
		if t, err := time.Parse(format, dateStr); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("unable to parse date: %s", dateStr)
}

// parseInt parses an integer from a string, stripping common formatting.
// Handles comma-separated thousands (e.g., "1,234") and other non-digit characters.
func (s *Scraper) parseInt(str string) (int, error) {
	// Remove common formatting characters
	cleaned := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, str)

	if cleaned == "" {
		return 0, fmt.Errorf("no digits found in string: %s", str)
	}

	return strconv.Atoi(cleaned)
}
