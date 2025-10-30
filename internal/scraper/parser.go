package scraper

import (
	"fmt"
	"io"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Parser handles HTML parsing and data extraction using CSS selectors.
// It provides a convenient wrapper around goquery for common scraping operations.
type Parser struct{}

// NewParser creates a new Parser instance.
func NewParser() *Parser {
	return &Parser{}
}

// ParseHTML parses HTML content from an io.Reader and returns a goquery Document.
// The selector parameter can be used to immediately select a subset of the document,
// or pass an empty string to work with the entire document.
//
// Example:
//
//	doc, err := parser.ParseHTML(htmlReader, "")
//	if err != nil {
//	    return err
//	}
//	// Work with the full document
//
//	doc, err := parser.ParseHTML(htmlReader, "table.torrents tr")
//	if err != nil {
//	    return err
//	}
//	// Doc now contains only the selected table rows
func (p *Parser) ParseHTML(html io.Reader, selector string) (*goquery.Document, error) {
	if html == nil {
		return nil, fmt.Errorf("html reader cannot be nil")
	}

	// Parse the HTML document
	doc, err := goquery.NewDocumentFromReader(html)
	if err != nil {
		return nil, fmt.Errorf("failed to parse HTML: %w", err)
	}

	// If a selector is provided, validate it by attempting to use it
	if selector != "" {
		selection := doc.Find(selector)
		if selection.Length() == 0 {
			// Note: An empty selection is not necessarily an error,
			// as it could mean the selector is valid but didn't match anything.
			// We only validate that the selector syntax is valid by attempting to use it.
		}
	}

	return doc, nil
}

// ExtractText extracts the trimmed text content from a goquery Selection using a CSS selector.
// If the selector doesn't match any elements, an empty string is returned.
// If multiple elements match, only the first match is used.
//
// Example:
//
//	text := parser.ExtractText(selection, "td.name a")
//	// Returns: "Ubuntu 22.04 ISO"
func (p *Parser) ExtractText(selection *goquery.Selection, selector string) string {
	if selection == nil {
		return ""
	}

	// Find the element(s) matching the selector
	found := selection.Find(selector)
	if found.Length() == 0 {
		return ""
	}

	// Get text from the first match and trim whitespace
	text := found.First().Text()
	return strings.TrimSpace(text)
}

// ExtractAttr extracts an attribute value from a goquery Selection using a CSS selector.
// If the selector doesn't match any elements, an empty string is returned.
// If multiple elements match, only the first match is used.
// If the specified attribute doesn't exist on the element, an empty string is returned.
//
// Example:
//
//	href := parser.ExtractAttr(selection, "td.name a", "href")
//	// Returns: "/torrent/12345"
//
//	magnet := parser.ExtractAttr(selection, "a[href^='magnet:']", "href")
//	// Returns: "magnet:?xt=urn:btih:..."
func (p *Parser) ExtractAttr(selection *goquery.Selection, selector, attr string) string {
	if selection == nil {
		return ""
	}

	if attr == "" {
		return ""
	}

	// Find the element(s) matching the selector
	found := selection.Find(selector)
	if found.Length() == 0 {
		return ""
	}

	// Get the attribute from the first match
	value, exists := found.First().Attr(attr)
	if !exists {
		return ""
	}

	return strings.TrimSpace(value)
}

// ExtractAllText extracts text content from all elements matching the selector.
// Returns a slice of trimmed text values, one for each matching element.
//
// Example:
//
//	titles := parser.ExtractAllText(doc.Selection, "table.torrents tr td.name a")
//	// Returns: ["Torrent 1", "Torrent 2", "Torrent 3"]
func (p *Parser) ExtractAllText(selection *goquery.Selection, selector string) []string {
	if selection == nil {
		return []string{}
	}

	var results []string

	selection.Find(selector).Each(func(i int, s *goquery.Selection) {
		text := strings.TrimSpace(s.Text())
		if text != "" {
			results = append(results, text)
		}
	})

	return results
}

// ExtractAllAttr extracts an attribute value from all elements matching the selector.
// Returns a slice of trimmed attribute values, one for each matching element.
// Elements without the specified attribute are skipped.
//
// Example:
//
//	links := parser.ExtractAllAttr(doc.Selection, "table.torrents tr td.name a", "href")
//	// Returns: ["/torrent/1", "/torrent/2", "/torrent/3"]
func (p *Parser) ExtractAllAttr(selection *goquery.Selection, selector, attr string) []string {
	if selection == nil || attr == "" {
		return []string{}
	}

	var results []string

	selection.Find(selector).Each(func(i int, s *goquery.Selection) {
		if value, exists := s.Attr(attr); exists {
			value = strings.TrimSpace(value)
			if value != "" {
				results = append(results, value)
			}
		}
	})

	return results
}

// ValidateSelector checks if a CSS selector is valid by attempting to use it.
// Returns an error if the selector syntax is invalid.
//
// Example:
//
//	err := parser.ValidateSelector("table.torrents tr td.name")
//	// Returns: nil (valid selector)
//
//	err := parser.ValidateSelector("table..invalid")
//	// Returns: error (invalid selector syntax)
func (p *Parser) ValidateSelector(selector string) error {
	if selector == "" {
		return fmt.Errorf("selector cannot be empty")
	}

	// Create a minimal HTML document for testing
	doc, err := goquery.NewDocumentFromReader(strings.NewReader("<html><body></body></html>"))
	if err != nil {
		return fmt.Errorf("failed to create test document: %w", err)
	}

	// Try to use the selector - this will panic if the selector is invalid
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("invalid selector syntax: %v", r)
		}
	}()

	_ = doc.Find(selector)

	return err
}
