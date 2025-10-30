package config

import (
	"fmt"
	"os"
	"regexp"
	"time"

	"gopkg.in/yaml.v3"
)

// Config represents the complete application configuration
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Scraping ScrapingConfig `yaml:"scraping"`
	RSS      RSSConfig      `yaml:"rss"`
	Sites    []SiteConfig   `yaml:"sites"`
	Logging  LoggingConfig  `yaml:"logging"`
}

// ServerConfig defines HTTP server settings
type ServerConfig struct {
	Port              int  `yaml:"port"`
	ReadTimeoutSecs   int  `yaml:"read_timeout"`
	WriteTimeoutSecs  int  `yaml:"write_timeout"`
	Debug             bool `yaml:"debug"`

	// Computed fields (not from YAML)
	ReadTimeout  time.Duration `yaml:"-"`
	WriteTimeout time.Duration `yaml:"-"`
}

// ScrapingConfig defines scraping behavior settings
type ScrapingConfig struct {
	IntervalMinutes       int    `yaml:"interval_minutes"`
	TimeoutSeconds        int    `yaml:"timeout_seconds"`
	UserAgent             string `yaml:"user_agent"`
	MaxResults            int    `yaml:"max_results"`
	CacheExpirationHours  int    `yaml:"cache_expiration_hours"`
	ConcurrentScrapers    int    `yaml:"concurrent_scrapers"`
}

// RSSConfig defines RSS feed metadata
type RSSConfig struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Link        string `yaml:"link"`
	MaxItems    int    `yaml:"max_items"`
}

// SiteConfig defines a single torrent site configuration
type SiteConfig struct {
	Name                   string   `yaml:"name"`
	URL                    string   `yaml:"url"`
	Enabled                bool     `yaml:"enabled"`
	Patterns               []string `yaml:"patterns"`
	Selector               string   `yaml:"selector"`
	TitleSelector          string   `yaml:"title_selector"`
	LinkSelector           string   `yaml:"link_selector"`
	MagnetSelector         string   `yaml:"magnet_selector"`
	DateSelector           string   `yaml:"date_selector"`
	SizeSelector           string   `yaml:"size_selector"`
	SeedersSelector        string   `yaml:"seeders_selector"`
	LeechersSelector       string   `yaml:"leechers_selector"`
	FetchMagnetFromDetails bool     `yaml:"fetch_magnet_from_details"`

	// CompiledPatterns stores compiled regex patterns for efficient matching
	CompiledPatterns []*regexp.Regexp `yaml:"-"`
}

// LoggingConfig defines logging settings
type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
	Output string `yaml:"output"`
	File   string `yaml:"file"`
}

// LoadConfig reads and parses the configuration file from the given path.
// It also compiles regex patterns and applies default values where needed.
func LoadConfig(path string) (*Config, error) {
	// Read the configuration file
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// Parse YAML
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Apply defaults
	cfg.setDefaults()

	// Compile regex patterns for each site
	for i := range cfg.Sites {
		if err := cfg.Sites[i].compilePatterns(); err != nil {
			return nil, fmt.Errorf("failed to compile patterns for site %s: %w", cfg.Sites[i].Name, err)
		}
	}

	// Validate configuration
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &cfg, nil
}

// setDefaults applies reasonable default values for missing configuration fields
func (c *Config) setDefaults() {
	// Server defaults
	if c.Server.Port == 0 {
		c.Server.Port = 8080
	}
	if c.Server.ReadTimeoutSecs == 0 {
		c.Server.ReadTimeoutSecs = 30
	}
	if c.Server.WriteTimeoutSecs == 0 {
		c.Server.WriteTimeoutSecs = 30
	}
	// Convert seconds to time.Duration
	c.Server.ReadTimeout = time.Duration(c.Server.ReadTimeoutSecs) * time.Second
	c.Server.WriteTimeout = time.Duration(c.Server.WriteTimeoutSecs) * time.Second

	// Scraping defaults
	if c.Scraping.IntervalMinutes == 0 {
		c.Scraping.IntervalMinutes = 30
	}
	if c.Scraping.TimeoutSeconds == 0 {
		c.Scraping.TimeoutSeconds = 15
	}
	if c.Scraping.UserAgent == "" {
		c.Scraping.UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	}
	if c.Scraping.MaxResults == 0 {
		c.Scraping.MaxResults = 100
	}
	if c.Scraping.CacheExpirationHours == 0 {
		c.Scraping.CacheExpirationHours = 48
	}
	if c.Scraping.ConcurrentScrapers == 0 {
		c.Scraping.ConcurrentScrapers = 3
	}

	// RSS defaults
	if c.RSS.Title == "" {
		c.RSS.Title = "Torrent RSS Feed"
	}
	if c.RSS.Description == "" {
		c.RSS.Description = "Aggregated torrent feed from multiple sources"
	}
	if c.RSS.Link == "" {
		c.RSS.Link = fmt.Sprintf("http://localhost:%d", c.Server.Port)
	}
	if c.RSS.MaxItems == 0 {
		c.RSS.MaxItems = 50
	}

	// Logging defaults
	if c.Logging.Level == "" {
		c.Logging.Level = "info"
	}
	if c.Logging.Format == "" {
		c.Logging.Format = "text"
	}
	if c.Logging.Output == "" {
		c.Logging.Output = "stdout"
	}
}

// Validate checks if the configuration is valid and returns an error if not
func (c *Config) Validate() error {
	// Validate server config
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("invalid port number: %d (must be between 1 and 65535)", c.Server.Port)
	}
	if c.Server.ReadTimeout < 0 {
		return fmt.Errorf("read_timeout cannot be negative")
	}
	if c.Server.WriteTimeout < 0 {
		return fmt.Errorf("write_timeout cannot be negative")
	}

	// Validate scraping config
	if c.Scraping.IntervalMinutes < 1 {
		return fmt.Errorf("interval_minutes must be at least 1")
	}
	if c.Scraping.TimeoutSeconds < 1 {
		return fmt.Errorf("timeout_seconds must be at least 1")
	}
	if c.Scraping.MaxResults < 1 {
		return fmt.Errorf("max_results must be at least 1")
	}
	if c.Scraping.CacheExpirationHours < 1 {
		return fmt.Errorf("cache_expiration_hours must be at least 1")
	}
	if c.Scraping.ConcurrentScrapers < 1 {
		return fmt.Errorf("concurrent_scrapers must be at least 1")
	}

	// Validate RSS config
	if c.RSS.Title == "" {
		return fmt.Errorf("rss title cannot be empty")
	}
	if c.RSS.Description == "" {
		return fmt.Errorf("rss description cannot be empty")
	}
	if c.RSS.Link == "" {
		return fmt.Errorf("rss link cannot be empty")
	}
	if c.RSS.MaxItems < 1 {
		return fmt.Errorf("rss max_items must be at least 1")
	}

	// Validate sites config
	if len(c.Sites) == 0 {
		return fmt.Errorf("at least one site must be configured")
	}

	enabledSites := 0
	for _, site := range c.Sites {
		if site.Enabled {
			enabledSites++
			if err := site.validate(); err != nil {
				return fmt.Errorf("site %s validation failed: %w", site.Name, err)
			}
		}
	}

	if enabledSites == 0 {
		return fmt.Errorf("at least one site must be enabled")
	}

	// Validate logging config
	validLevels := map[string]bool{"debug": true, "info": true, "warn": true, "error": true}
	if !validLevels[c.Logging.Level] {
		return fmt.Errorf("invalid log level: %s (must be debug, info, warn, or error)", c.Logging.Level)
	}

	validFormats := map[string]bool{"text": true, "json": true}
	if !validFormats[c.Logging.Format] {
		return fmt.Errorf("invalid log format: %s (must be text or json)", c.Logging.Format)
	}

	validOutputs := map[string]bool{"stdout": true, "file": true}
	if !validOutputs[c.Logging.Output] {
		return fmt.Errorf("invalid log output: %s (must be stdout or file)", c.Logging.Output)
	}

	if c.Logging.Output == "file" && c.Logging.File == "" {
		return fmt.Errorf("log file path must be specified when output is 'file'")
	}

	return nil
}

// validate checks if the site configuration is valid
func (s *SiteConfig) validate() error {
	if s.Name == "" {
		return fmt.Errorf("site name cannot be empty")
	}
	if s.URL == "" {
		return fmt.Errorf("site URL cannot be empty")
	}
	if s.Selector == "" {
		return fmt.Errorf("selector cannot be empty")
	}
	if s.TitleSelector == "" {
		return fmt.Errorf("title_selector cannot be empty")
	}
	if s.LinkSelector == "" {
		return fmt.Errorf("link_selector cannot be empty")
	}
	if len(s.Patterns) == 0 {
		return fmt.Errorf("at least one pattern must be specified")
	}
	if len(s.CompiledPatterns) == 0 {
		return fmt.Errorf("patterns must be compiled before validation")
	}
	return nil
}

// compilePatterns compiles all regex patterns for the site
func (s *SiteConfig) compilePatterns() error {
	s.CompiledPatterns = make([]*regexp.Regexp, 0, len(s.Patterns))

	for _, pattern := range s.Patterns {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf("invalid pattern %q: %w", pattern, err)
		}
		s.CompiledPatterns = append(s.CompiledPatterns, re)
	}

	return nil
}
