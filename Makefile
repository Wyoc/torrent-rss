# Torrent RSS Service Makefile

# Variables
APP_NAME := torrent-rss
DOCKER_IMAGE := $(APP_NAME)
DOCKER_TAG := latest
DOCKER_REGISTRY ?= # Set your registry here if needed
GO_VERSION := 1.22
PORT := 8080

# Go commands
GOCMD := go
GOBUILD := $(GOCMD) build
GOTEST := $(GOCMD) test
GOGET := $(GOCMD) get
GOMOD := $(GOCMD) mod
GOFMT := $(GOCMD) fmt
GOVET := $(GOCMD) vet

# Build paths
BUILD_DIR := build
MAIN_PATH := ./cmd/server
BINARY_NAME := $(APP_NAME)
BINARY_PATH := $(BUILD_DIR)/$(BINARY_NAME)

# Docker compose
COMPOSE := docker-compose
COMPOSE_FILE := docker-compose.yml

# Colors for output
COLOR_RESET := \033[0m
COLOR_BOLD := \033[1m
COLOR_GREEN := \033[32m
COLOR_YELLOW := \033[33m
COLOR_BLUE := \033[34m

.PHONY: all
all: help

##@ General

.PHONY: help
help: ## Display this help message
	@awk 'BEGIN {FS = ":.*##"; printf "\n$(COLOR_BOLD)Usage:$(COLOR_RESET)\n  make $(COLOR_BLUE)<target>$(COLOR_RESET)\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  $(COLOR_BLUE)%-15s$(COLOR_RESET) %s\n", $$1, $$2 } /^##@/ { printf "\n$(COLOR_BOLD)%s$(COLOR_RESET)\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

.PHONY: init
init: ## Initialize project (install dependencies)
	@echo "$(COLOR_GREEN)Initializing project...$(COLOR_RESET)"
	@$(GOMOD) download
	@$(GOMOD) tidy
	@mkdir -p $(BUILD_DIR)
	@mkdir -p configs
	@if [ ! -f configs/config.yaml ]; then \
		cp configs/config.example.yaml configs/config.yaml 2>/dev/null || \
		echo "Note: Create configs/config.yaml from configs/config.example.yaml"; \
	fi
	@echo "$(COLOR_GREEN)✓ Project initialized$(COLOR_RESET)"

.PHONY: deps
deps: ## Download and verify dependencies
	@echo "$(COLOR_GREEN)Downloading dependencies...$(COLOR_RESET)"
	@$(GOMOD) download
	@$(GOMOD) verify
	@echo "$(COLOR_GREEN)✓ Dependencies ready$(COLOR_RESET)"

.PHONY: tidy
tidy: ## Tidy go modules
	@echo "$(COLOR_GREEN)Tidying modules...$(COLOR_RESET)"
	@$(GOMOD) tidy
	@echo "$(COLOR_GREEN)✓ Modules tidied$(COLOR_RESET)"

##@ Building

.PHONY: build
build: ## Build the application binary
	@echo "$(COLOR_GREEN)Building $(BINARY_NAME)...$(COLOR_RESET)"
	@mkdir -p $(BUILD_DIR)
	@$(GOBUILD) -o $(BINARY_PATH) $(MAIN_PATH)
	@echo "$(COLOR_GREEN)✓ Build complete: $(BINARY_PATH)$(COLOR_RESET)"

.PHONY: build-linux
build-linux: ## Build for Linux amd64
	@echo "$(COLOR_GREEN)Building for Linux amd64...$(COLOR_RESET)"
	@mkdir -p $(BUILD_DIR)
	@GOOS=linux GOARCH=amd64 $(GOBUILD) -o $(BINARY_PATH)-linux-amd64 $(MAIN_PATH)
	@echo "$(COLOR_GREEN)✓ Linux build complete$(COLOR_RESET)"

.PHONY: build-all
build-all: ## Build for multiple platforms
	@echo "$(COLOR_GREEN)Building for all platforms...$(COLOR_RESET)"
	@mkdir -p $(BUILD_DIR)
	@GOOS=linux GOARCH=amd64 $(GOBUILD) -o $(BINARY_PATH)-linux-amd64 $(MAIN_PATH)
	@GOOS=linux GOARCH=arm64 $(GOBUILD) -o $(BINARY_PATH)-linux-arm64 $(MAIN_PATH)
	@GOOS=darwin GOARCH=amd64 $(GOBUILD) -o $(BINARY_PATH)-darwin-amd64 $(MAIN_PATH)
	@GOOS=darwin GOARCH=arm64 $(GOBUILD) -o $(BINARY_PATH)-darwin-arm64 $(MAIN_PATH)
	@GOOS=windows GOARCH=amd64 $(GOBUILD) -o $(BINARY_PATH)-windows-amd64.exe $(MAIN_PATH)
	@echo "$(COLOR_GREEN)✓ All platforms built$(COLOR_RESET)"

.PHONY: clean
clean: ## Remove build artifacts
	@echo "$(COLOR_YELLOW)Cleaning build artifacts...$(COLOR_RESET)"
	@rm -rf $(BUILD_DIR)
	@$(GOCMD) clean
	@echo "$(COLOR_GREEN)✓ Clean complete$(COLOR_RESET)"

##@ Running

.PHONY: run
run: ## Run the application locally
	@echo "$(COLOR_GREEN)Running $(APP_NAME)...$(COLOR_RESET)"
	@$(GOCMD) run $(MAIN_PATH)/main.go

.PHONY: run-build
run-build: build ## Build and run the application
	@echo "$(COLOR_GREEN)Running built binary...$(COLOR_RESET)"
	@$(BINARY_PATH)

##@ Testing

.PHONY: test
test: ## Run tests
	@echo "$(COLOR_GREEN)Running tests...$(COLOR_RESET)"
	@$(GOTEST) -v -race ./...

.PHONY: test-coverage
test-coverage: ## Run tests with coverage
	@echo "$(COLOR_GREEN)Running tests with coverage...$(COLOR_RESET)"
	@$(GOTEST) -v -race -coverprofile=coverage.out -covermode=atomic ./...
	@$(GOCMD) tool cover -html=coverage.out -o coverage.html
	@echo "$(COLOR_GREEN)✓ Coverage report: coverage.html$(COLOR_RESET)"

.PHONY: test-short
test-short: ## Run short tests only
	@echo "$(COLOR_GREEN)Running short tests...$(COLOR_RESET)"
	@$(GOTEST) -short ./...

.PHONY: bench
bench: ## Run benchmarks
	@echo "$(COLOR_GREEN)Running benchmarks...$(COLOR_RESET)"
	@$(GOTEST) -bench=. -benchmem ./...

##@ Code Quality

.PHONY: fmt
fmt: ## Format code
	@echo "$(COLOR_GREEN)Formatting code...$(COLOR_RESET)"
	@$(GOFMT) ./...
	@echo "$(COLOR_GREEN)✓ Code formatted$(COLOR_RESET)"

.PHONY: vet
vet: ## Run go vet
	@echo "$(COLOR_GREEN)Running go vet...$(COLOR_RESET)"
	@$(GOVET) ./...
	@echo "$(COLOR_GREEN)✓ Vet complete$(COLOR_RESET)"

.PHONY: lint
lint: ## Run linter (requires golangci-lint)
	@echo "$(COLOR_GREEN)Running linter...$(COLOR_RESET)"
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
		echo "$(COLOR_GREEN)✓ Lint complete$(COLOR_RESET)"; \
	else \
		echo "$(COLOR_YELLOW)⚠ golangci-lint not installed. Run: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest$(COLOR_RESET)"; \
	fi

.PHONY: check
check: fmt vet test ## Run all checks (fmt, vet, test)
	@echo "$(COLOR_GREEN)✓ All checks passed$(COLOR_RESET)"

##@ Docker

.PHONY: docker-build
docker-build: ## Build Docker image
	@echo "$(COLOR_GREEN)Building Docker image...$(COLOR_RESET)"
	@docker build -f docker/Dockerfile -t $(DOCKER_IMAGE):$(DOCKER_TAG) .
	@echo "$(COLOR_GREEN)✓ Docker image built: $(DOCKER_IMAGE):$(DOCKER_TAG)$(COLOR_RESET)"

.PHONY: docker-run
docker-run: ## Run Docker container
	@echo "$(COLOR_GREEN)Running Docker container...$(COLOR_RESET)"
	@docker run --rm -p $(PORT):$(PORT) \
		-v $(PWD)/configs/config.yaml:/app/config.yaml:ro \
		$(DOCKER_IMAGE):$(DOCKER_TAG)

.PHONY: docker-up
docker-up: ## Start services with docker-compose
	@echo "$(COLOR_GREEN)Starting services...$(COLOR_RESET)"
	@$(COMPOSE) -f $(COMPOSE_FILE) up -d
	@echo "$(COLOR_GREEN)✓ Services started$(COLOR_RESET)"
	@echo "$(COLOR_BLUE)RSS Feed: http://localhost:$(PORT)/rss$(COLOR_RESET)"
	@echo "$(COLOR_BLUE)Health: http://localhost:$(PORT)/health$(COLOR_RESET)"

.PHONY: docker-down
docker-down: ## Stop services with docker-compose
	@echo "$(COLOR_YELLOW)Stopping services...$(COLOR_RESET)"
	@$(COMPOSE) -f $(COMPOSE_FILE) down
	@echo "$(COLOR_GREEN)✓ Services stopped$(COLOR_RESET)"

.PHONY: docker-restart
docker-restart: docker-down docker-up ## Restart services

.PHONY: docker-rebuild
docker-rebuild: ## Rebuild and restart services
	@echo "$(COLOR_GREEN)Rebuilding services...$(COLOR_RESET)"
	@$(COMPOSE) -f $(COMPOSE_FILE) up -d --build
	@echo "$(COLOR_GREEN)✓ Services rebuilt and restarted$(COLOR_RESET)"

.PHONY: docker-logs
docker-logs: ## Show docker-compose logs
	@$(COMPOSE) -f $(COMPOSE_FILE) logs -f

.PHONY: docker-ps
docker-ps: ## Show running containers
	@$(COMPOSE) -f $(COMPOSE_FILE) ps

.PHONY: docker-clean
docker-clean: ## Remove Docker images and containers
	@echo "$(COLOR_YELLOW)Cleaning Docker resources...$(COLOR_RESET)"
	@$(COMPOSE) -f $(COMPOSE_FILE) down -v --rmi local
	@echo "$(COLOR_GREEN)✓ Docker resources cleaned$(COLOR_RESET)"

.PHONY: docker-push
docker-push: ## Push Docker image to registry
	@if [ -z "$(DOCKER_REGISTRY)" ]; then \
		echo "$(COLOR_YELLOW)⚠ DOCKER_REGISTRY not set$(COLOR_RESET)"; \
		exit 1; \
	fi
	@echo "$(COLOR_GREEN)Pushing to $(DOCKER_REGISTRY)...$(COLOR_RESET)"
	@docker tag $(DOCKER_IMAGE):$(DOCKER_TAG) $(DOCKER_REGISTRY)/$(DOCKER_IMAGE):$(DOCKER_TAG)
	@docker push $(DOCKER_REGISTRY)/$(DOCKER_IMAGE):$(DOCKER_TAG)
	@echo "$(COLOR_GREEN)✓ Image pushed$(COLOR_RESET)"

##@ Utilities

.PHONY: logs
logs: docker-logs ## Alias for docker-logs

.PHONY: status
status: docker-ps ## Show service status

.PHONY: health
health: ## Check service health
	@echo "$(COLOR_GREEN)Checking service health...$(COLOR_RESET)"
	@curl -f http://localhost:$(PORT)/health && echo "\n$(COLOR_GREEN)✓ Service is healthy$(COLOR_RESET)" || echo "$(COLOR_YELLOW)⚠ Service is not responding$(COLOR_RESET)"

.PHONY: rss
rss: ## Fetch RSS feed
	@echo "$(COLOR_GREEN)Fetching RSS feed...$(COLOR_RESET)"
	@curl -s http://localhost:$(PORT)/rss | head -n 50

.PHONY: stats
stats: ## Show service statistics
	@echo "$(COLOR_GREEN)Fetching statistics...$(COLOR_RESET)"
	@curl -s http://localhost:$(PORT)/stats | jq . || curl -s http://localhost:$(PORT)/stats

.PHONY: config-check
config-check: ## Validate configuration file
	@echo "$(COLOR_GREEN)Checking configuration...$(COLOR_RESET)"
	@if [ -f configs/config.yaml ]; then \
		echo "$(COLOR_GREEN)✓ Configuration file exists$(COLOR_RESET)"; \
	else \
		echo "$(COLOR_YELLOW)⚠ Configuration file not found$(COLOR_RESET)"; \
		exit 1; \
	fi

##@ Installation

.PHONY: install-tools
install-tools: ## Install development tools
	@echo "$(COLOR_GREEN)Installing development tools...$(COLOR_RESET)"
	@$(GOCMD) install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@echo "$(COLOR_GREEN)✓ Tools installed$(COLOR_RESET)"

##@ Project Setup

.PHONY: setup
setup: init install-tools ## Complete project setup
	@echo "$(COLOR_GREEN)✓ Project setup complete!$(COLOR_RESET)"
	@echo ""
	@echo "$(COLOR_BOLD)Next steps:$(COLOR_RESET)"
	@echo "  1. Configure configs/config.yaml with your torrent sites"
	@echo "  2. Run: $(COLOR_BLUE)make docker-up$(COLOR_RESET)"
	@echo "  3. Access RSS feed: $(COLOR_BLUE)http://localhost:$(PORT)/rss$(COLOR_RESET)"
	@echo ""

.PHONY: dev
dev: check run ## Run all checks and start development server

##@ Information

.PHONY: version
version: ## Show Go version
	@$(GOCMD) version

.PHONY: info
info: ## Show project information
	@echo "$(COLOR_BOLD)Project Information:$(COLOR_RESET)"
	@echo "  Name:        $(APP_NAME)"
	@echo "  Docker Image: $(DOCKER_IMAGE):$(DOCKER_TAG)"
	@echo "  Port:        $(PORT)"
	@echo "  Go Version:  $(GO_VERSION)"
	@echo ""
	@echo "$(COLOR_BOLD)Paths:$(COLOR_RESET)"
	@echo "  Binary:      $(BINARY_PATH)"
	@echo "  Main:        $(MAIN_PATH)"
	@echo "  Config:      configs/config.yaml"
	@echo ""
