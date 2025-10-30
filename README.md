# Torrent RSS Service

A lightweight, containerized Go service that scrapes torrent websites based on configurable patterns and exposes matching torrents via an RSS feed. Designed to integrate seamlessly with torrent clients like qBittorrent.

## Features

- **Multi-site Support**: Scrape multiple torrent websites simultaneously
- **Pattern Matching**: Flexible regex-based filtering for torrent titles
- **RSS 2.0 Feed**: Standard RSS format compatible with all major torrent clients
- **Dockerized**: Easy deployment and isolation
- **Configuration-driven**: YAML-based configuration for sites and patterns
- **Scheduled Scraping**: Automatic periodic updates with configurable intervals
- **Caching**: Efficient in-memory caching to minimize redundant scraping
- **Health Checks**: Built-in health endpoint for monitoring

## Quick Start

### Prerequisites

- Docker and Docker Compose (recommended)
- OR Go 1.22+ (for local development)

### Using Docker Compose (Recommended)

1. Clone the repository:
```bash
git clone <repository-url>
cd torrent-rss
```

2. Configure your torrent sites:
```bash
cp configs/config.example.yaml configs/config.yaml
# Edit configs/config.yaml with your preferred sites and patterns
```

3. Start the service:
```bash
make docker-up
```

4. Access the RSS feed:
```
http://localhost:8080/rss
```

### Local Development

1. Initialize the project:
```bash
make init
```

2. Configure your torrent sites:
```bash
cp configs/config.example.yaml configs/config.yaml
# Edit configs/config.yaml
```

3. Run the service:
```bash
make run
```

## Configuration

Edit `configs/config.yaml` to configure the service. See `configs/config.example.yaml` for detailed examples.

### Server Configuration

```yaml
server:
  port: 8080
  read_timeout: 30
  write_timeout: 30
  debug: false
```

### Scraping Configuration

```yaml
scraping:
  interval_minutes: 30      # How often to scrape
  timeout_seconds: 15       # HTTP timeout
  max_results: 100          # Max items in cache
  cache_expiration_hours: 48
```

### Site Configuration

```yaml
sites:
  - name: "Example Site"
    url: "https://example.com/recent"
    enabled: true
    patterns:
      - "(?i)ubuntu.*iso"
      - "(?i)debian.*\\d{2}"
    selector: "table.torrent-list tr"
    title_selector: "td.name a"
    link_selector: "td.name a"
    magnet_selector: "a[href^='magnet:']"
```

### Pattern Examples

- `(?i)ubuntu.*iso` - Matches Ubuntu ISO files (case-insensitive)
- `(?i)season\\s+\\d{2}` - Matches TV show seasons
- `(?i)1080p.*x264` - Matches 1080p x264 videos
- `(?i)\\[\\d{4}\\]` - Matches items with years in brackets

## Integration with qBittorrent

1. Ensure the service is running
2. Open qBittorrent and go to **View → RSS Reader**
3. Right-click and select **Add new RSS subscription**
4. Enter the RSS feed URL: `http://localhost:8080/rss`
5. Configure automatic download rules in **RSS → RSS Downloader**

## API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/rss` | GET | Main RSS feed with all matched torrents |
| `/health` | GET | Health check endpoint |
| `/stats` | GET | Service statistics (items count, last update) |

## Makefile Commands

### Development
- `make init` - Initialize project and dependencies
- `make run` - Run locally without Docker
- `make dev` - Run all checks and start dev server
- `make build` - Build binary

### Testing
- `make test` - Run tests
- `make test-coverage` - Generate coverage report
- `make check` - Run fmt, vet, and test

### Docker
- `make docker-build` - Build Docker image
- `make docker-up` - Start services
- `make docker-down` - Stop services
- `make docker-rebuild` - Rebuild and restart
- `make docker-logs` - View logs

### Utilities
- `make health` - Check service health
- `make rss` - Fetch RSS feed
- `make stats` - View statistics
- `make help` - Show all available commands

## Project Structure

```
torrent-rss/
├── cmd/server/          # Application entry point
├── internal/            # Internal packages
│   ├── config/         # Configuration loader
│   ├── scraper/        # Scraper engine
│   ├── cache/          # In-memory cache
│   ├── rss/            # RSS feed builder
│   ├── scheduler/      # Scraping scheduler
│   └── server/         # HTTP server
├── configs/            # Configuration files
├── docker/             # Docker files
├── Makefile           # Build automation
└── README.md          # This file
```

## Development Status

This project is currently in active development.

### Phase 1: Project Setup ✅
- [x] Initialize Go module
- [x] Set up directory structure
- [x] Create Dockerfile
- [x] Create docker-compose.yml
- [x] Create example configuration

### Phase 2: Core Components (In Progress)
- [ ] Implement Config Loader
- [ ] Implement Cache
- [ ] Implement HTTP Server

### Upcoming Phases
- Phase 3: Scraping Engine
- Phase 4: RSS Generation
- Phase 5: Scheduling
- Phase 6: Enhancement
- Phase 7: Deployment

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## License

[Add your license here]

## Disclaimer

This tool is for educational purposes and personal use only. Please respect the terms of service of any websites you scrape and ensure you have permission to access their content. The authors are not responsible for any misuse of this software.
