package main

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yourusername/torrent-rss/internal/config"
	"github.com/yourusername/torrent-rss/internal/scraper"
)

func main() {
	fmt.Println("=== Torrent RSS Scraper Demo ===\n")

	// Create logger
	logger := logrus.New()
	logger.SetLevel(logrus.InfoLevel)
	logger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})

	// Create scraping configuration
	scrapingConfig := &config.ScrapingConfig{
		TimeoutSeconds: 15,
		UserAgent:      "Mozilla/5.0 (compatible; TorrentRSS/1.0)",
		MaxResults:     50,
	}

	// Create scraper instance
	scraperInstance := scraper.New(scrapingConfig, logger)

	// Example 1: Scrape with pattern matching for Ubuntu releases
	fmt.Println("Example 1: Scraping Ubuntu releases")
	fmt.Println("------------------------------------")

	ubuntuSite := config.SiteConfig{
		Name:             "Example Ubuntu Torrents",
		URL:              "https://example.com/ubuntu",
		Enabled:          true,
		Patterns:         []string{"(?i)ubuntu.*\\d+\\.\\d+"},
		Selector:         "tr.torrent-row",
		TitleSelector:    "td.name a",
		LinkSelector:     "td.name a",
		MagnetSelector:   "a.magnet-link",
		DateSelector:     "td.date",
		SizeSelector:     "td.size",
		SeedersSelector:  "td.seeders",
		LeechersSelector: "td.leechers",
	}

	// Compile patterns
	ubuntuPattern := regexp.MustCompile("(?i)ubuntu.*\\d+\\.\\d+")
	ubuntuSite.CompiledPatterns = []*regexp.Regexp{ubuntuPattern}

	// Note: This is a demo, so we're not actually making HTTP requests
	// In real usage, you would call: scraperInstance.Scrape(ctx, ubuntuSite)
	fmt.Printf("Site: %s\n", ubuntuSite.Name)
	fmt.Printf("URL: %s\n", ubuntuSite.URL)
	fmt.Printf("Patterns: %v\n", ubuntuSite.Patterns)
	fmt.Printf("Selectors configured: %d\n", 7)
	fmt.Println()

	// Example 2: Scrape with multiple patterns
	fmt.Println("Example 2: Scraping multiple distributions")
	fmt.Println("-------------------------------------------")

	multiSite := config.SiteConfig{
		Name:    "Example Multi-Distro Site",
		URL:     "https://example.com/linux",
		Enabled: true,
		Patterns: []string{
			"(?i)ubuntu",
			"(?i)debian",
			"(?i)fedora",
			"(?i)arch",
		},
		Selector:         "tr.torrent",
		TitleSelector:    "td.title a",
		LinkSelector:     "td.title a",
		MagnetSelector:   "a[href^='magnet:']",
		SizeSelector:     "td.size",
		SeedersSelector:  "td.seeders",
		LeechersSelector: "td.leechers",
	}

	// Compile patterns
	multiSite.CompiledPatterns = make([]*regexp.Regexp, 0)
	for _, pattern := range multiSite.Patterns {
		re := regexp.MustCompile(pattern)
		multiSite.CompiledPatterns = append(multiSite.CompiledPatterns, re)
	}

	fmt.Printf("Site: %s\n", multiSite.Name)
	fmt.Printf("URL: %s\n", multiSite.URL)
	fmt.Printf("Patterns: %v\n", multiSite.Patterns)
	fmt.Println()

	// Example 3: Show how the scraper would process items
	fmt.Println("Example 3: Scraper Processing Flow")
	fmt.Println("-----------------------------------")
	fmt.Println("1. Fetch HTML from site URL using HTTPClient")
	fmt.Println("2. Parse HTML document using Parser")
	fmt.Println("3. Find all elements matching main selector")
	fmt.Println("4. For each element:")
	fmt.Println("   - Extract title (required)")
	fmt.Println("   - Extract link (required)")
	fmt.Println("   - Extract magnet URL (optional)")
	fmt.Println("   - Extract date (optional)")
	fmt.Println("   - Extract size (optional)")
	fmt.Println("   - Extract seeders/leechers (optional)")
	fmt.Println("   - Generate unique GUID")
	fmt.Println("5. Apply pattern matching to filter results")
	fmt.Println("6. Return matched items")
	fmt.Println()

	// Example 4: Demonstrate pattern matching logic
	fmt.Println("Example 4: Pattern Matching Examples")
	fmt.Println("-------------------------------------")

	testTitles := []string{
		"Ubuntu 22.04 LTS Desktop ISO",
		"Windows 11 Pro ISO",
		"Debian 12.0 Server",
		"Fedora 39 Workstation",
		"MacOS Ventura",
	}

	pattern := regexp.MustCompile("(?i)(ubuntu|debian|fedora)")

	fmt.Println("Pattern: (ubuntu|debian|fedora) - case insensitive")
	for _, title := range testTitles {
		matches := pattern.MatchString(title)
		status := "✗"
		if matches {
			status = "✓"
		}
		fmt.Printf("  %s %s\n", status, title)
	}
	fmt.Println()

	// Example 5: GUID generation demonstration
	fmt.Println("Example 5: GUID Generation")
	fmt.Println("--------------------------")

	// Simulate GUID generation (using the scraper's logic)
	magnetURL1 := "magnet:?xt=urn:btih:abc123def456789&dn=Ubuntu+22.04"
	link := "https://example.com/torrent/12345"

	fmt.Printf("Magnet URL present: %s\n", magnetURL1)
	fmt.Printf("  → GUID extracted from info_hash: abc123def456789\n\n")

	fmt.Printf("No magnet URL, Link: %s\n", link)
	fmt.Printf("  → GUID generated from SHA256 hash of link\n")
	fmt.Println()

	// Example 6: Real-world scraping example (commented for demo)
	fmt.Println("Example 6: Real Scraping (code example)")
	fmt.Println("----------------------------------------")
	fmt.Println("```go")
	fmt.Println("// Create context with timeout")
	fmt.Println("ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)")
	fmt.Println("defer cancel()")
	fmt.Println("")
	fmt.Println("// Scrape the site")
	fmt.Println("items, err := scraperInstance.Scrape(ctx, siteConfig)")
	fmt.Println("if err != nil {")
	fmt.Println("    log.Fatalf(\"Scraping failed: %v\", err)")
	fmt.Println("}")
	fmt.Println("")
	fmt.Println("// Process results")
	fmt.Println("fmt.Printf(\"Found %d torrents\\n\", len(items))")
	fmt.Println("for _, item := range items {")
	fmt.Println("    fmt.Printf(\"Title: %s\\n\", item.Title)")
	fmt.Println("    fmt.Printf(\"Link: %s\\n\", item.Link)")
	fmt.Println("    fmt.Printf(\"Magnet: %s\\n\", item.MagnetURL)")
	fmt.Println("    fmt.Printf(\"Seeders: %d\\n\", item.Seeders)")
	fmt.Println("    fmt.Println()")
	fmt.Println("}")
	fmt.Println("```")
	fmt.Println()

	// Example 7: Error handling
	fmt.Println("Example 7: Error Handling")
	fmt.Println("-------------------------")
	fmt.Println("The scraper handles various error scenarios:")
	fmt.Println("  • HTTP errors (retries on 5xx, rate limiting)")
	fmt.Println("  • Invalid HTML (logs warning, continues)")
	fmt.Println("  • Missing required fields (skips item)")
	fmt.Println("  • Context cancellation (stops immediately)")
	fmt.Println("  • Partial results (returns what was scraped + error)")
	fmt.Println()

	fmt.Println("=== Demo Complete ===")

	// Show that scraper is properly initialized
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// This would fail because the URLs are fake, but it demonstrates the interface
	fmt.Println("\nNote: To actually scrape sites, provide valid site configurations")
	fmt.Println("and ensure the sites are accessible. See config/config.yaml for examples.")

	_ = ctx
	_ = scraperInstance
}
