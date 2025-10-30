package config

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	// This test assumes the config file exists at the standard location
	configPath := "../../configs/config.yaml"

	// Check if file exists, skip test if not
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		t.Skip("Config file not found, skipping test")
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Verify some basic values
	if cfg.Server.Port == 0 {
		t.Error("Server port should not be 0")
	}
	if cfg.Server.ReadTimeout == 0 {
		t.Error("Read timeout should not be 0")
	}
	if cfg.RSS.Title == "" {
		t.Error("RSS title should not be empty")
	}
	if len(cfg.Sites) == 0 {
		t.Error("At least one site should be configured")
	}

	// Check that patterns were compiled
	for _, site := range cfg.Sites {
		if site.Enabled && len(site.CompiledPatterns) == 0 {
			t.Errorf("Site %s has no compiled patterns", site.Name)
		}
	}
}

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name      string
		config    Config
		wantError bool
	}{
		{
			name: "invalid port - too low",
			config: Config{
				Server: ServerConfig{
					Port:             0,
					ReadTimeoutSecs:  30,
					WriteTimeoutSecs: 30,
				},
			},
			wantError: true,
		},
		{
			name: "invalid port - too high",
			config: Config{
				Server: ServerConfig{
					Port:             70000,
					ReadTimeoutSecs:  30,
					WriteTimeoutSecs: 30,
				},
			},
			wantError: true,
		},
		{
			name: "no sites configured",
			config: Config{
				Server: ServerConfig{
					Port:             8080,
					ReadTimeoutSecs:  30,
					WriteTimeoutSecs: 30,
				},
				Scraping: ScrapingConfig{
					IntervalMinutes:      30,
					TimeoutSeconds:       15,
					MaxResults:           100,
					CacheExpirationHours: 48,
					ConcurrentScrapers:   3,
				},
				RSS: RSSConfig{
					Title:       "Test",
					Description: "Test",
					Link:        "http://localhost",
					MaxItems:    50,
				},
				Sites: []SiteConfig{},
				Logging: LoggingConfig{
					Level:  "info",
					Format: "text",
					Output: "stdout",
				},
			},
			wantError: true,
		},
		{
			name: "invalid log level",
			config: Config{
				Server: ServerConfig{
					Port:             8080,
					ReadTimeoutSecs:  30,
					WriteTimeoutSecs: 30,
				},
				Scraping: ScrapingConfig{
					IntervalMinutes:      30,
					TimeoutSeconds:       15,
					MaxResults:           100,
					CacheExpirationHours: 48,
					ConcurrentScrapers:   3,
				},
				RSS: RSSConfig{
					Title:       "Test",
					Description: "Test",
					Link:        "http://localhost",
					MaxItems:    50,
				},
				Sites: []SiteConfig{
					{
						Name:            "Test",
						URL:             "http://example.com",
						Enabled:         true,
						Patterns:        []string{"test"},
						Selector:        "div",
						TitleSelector:   "a",
						LinkSelector:    "a",
						CompiledPatterns: []*regexp.Regexp{regexp.MustCompile("test")},
					},
				},
				Logging: LoggingConfig{
					Level:  "invalid",
					Format: "text",
					Output: "stdout",
				},
			},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if (err != nil) != tt.wantError {
				t.Errorf("Validate() error = %v, wantError %v", err, tt.wantError)
			}
		})
	}
}

func TestCompilePatterns(t *testing.T) {
	site := SiteConfig{
		Name:     "Test",
		Patterns: []string{"(?i)test", "(?i)sample"},
	}

	err := site.compilePatterns()
	if err != nil {
		t.Fatalf("Failed to compile patterns: %v", err)
	}

	if len(site.CompiledPatterns) != 2 {
		t.Errorf("Expected 2 compiled patterns, got %d", len(site.CompiledPatterns))
	}

	// Test with invalid pattern
	invalidSite := SiteConfig{
		Name:     "Invalid",
		Patterns: []string{"[invalid("},
	}

	err = invalidSite.compilePatterns()
	if err == nil {
		t.Error("Expected error for invalid regex pattern")
	}
}

func TestSetDefaults(t *testing.T) {
	// Create a minimal config
	cfg := &Config{}
	cfg.setDefaults()

	// Check that defaults were applied
	if cfg.Server.Port != 8080 {
		t.Errorf("Expected default port 8080, got %d", cfg.Server.Port)
	}
	if cfg.Server.ReadTimeoutSecs != 30 {
		t.Errorf("Expected default read timeout 30, got %d", cfg.Server.ReadTimeoutSecs)
	}
	if cfg.Scraping.IntervalMinutes != 30 {
		t.Errorf("Expected default interval 30, got %d", cfg.Scraping.IntervalMinutes)
	}
	if cfg.RSS.Title != "Torrent RSS Feed" {
		t.Errorf("Expected default RSS title, got %s", cfg.RSS.Title)
	}
	if cfg.Logging.Level != "info" {
		t.Errorf("Expected default log level info, got %s", cfg.Logging.Level)
	}
}

func TestLoadConfigWithTempFile(t *testing.T) {
	// Create a temporary config file
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "test-config.yaml")

	configContent := `
server:
  port: 9090
  read_timeout: 45
  write_timeout: 45
  debug: true

scraping:
  interval_minutes: 60
  timeout_seconds: 20
  user_agent: "test-agent"
  max_results: 50
  cache_expiration_hours: 24
  concurrent_scrapers: 5

rss:
  title: "Test RSS"
  description: "Test Description"
  link: "http://test.local"
  max_items: 25

sites:
  - name: "Test Site"
    url: "http://example.com"
    enabled: true
    patterns:
      - "(?i)test"
    selector: "div.torrent"
    title_selector: "h2"
    link_selector: "a"
    magnet_selector: "a[href^='magnet:']"
    date_selector: "span.date"
    size_selector: "span.size"
    seeders_selector: "span.seeders"
    leechers_selector: "span.leechers"
    fetch_magnet_from_details: true

logging:
  level: "debug"
  format: "json"
  output: "stdout"
`

	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write test config: %v", err)
	}

	// Load the config
	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Verify loaded values
	if cfg.Server.Port != 9090 {
		t.Errorf("Expected port 9090, got %d", cfg.Server.Port)
	}
	if cfg.Server.Debug != true {
		t.Error("Expected debug mode to be true")
	}
	if cfg.Scraping.IntervalMinutes != 60 {
		t.Errorf("Expected interval 60, got %d", cfg.Scraping.IntervalMinutes)
	}
	if cfg.RSS.Title != "Test RSS" {
		t.Errorf("Expected title 'Test RSS', got %s", cfg.RSS.Title)
	}
	if len(cfg.Sites) != 1 {
		t.Fatalf("Expected 1 site, got %d", len(cfg.Sites))
	}
	if cfg.Sites[0].Name != "Test Site" {
		t.Errorf("Expected site name 'Test Site', got %s", cfg.Sites[0].Name)
	}
	if len(cfg.Sites[0].CompiledPatterns) != 1 {
		t.Errorf("Expected 1 compiled pattern, got %d", len(cfg.Sites[0].CompiledPatterns))
	}
}
