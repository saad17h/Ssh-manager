# SSH Manager Makefile

BINARY_NAME := ssh-manager
VERSION := 1.0.0
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "dev")
BUILD_DATE := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS := -ldflags "-X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE) -s -w"

# Directories
PREFIX ?= /usr/local
BINDIR := $(PREFIX)/bin
ETCDIR := /etc/ssh-manager
VARDIR := /var/lib/ssh-manager
LOGDIR := /var/log/ssh-manager

# Go settings
GO := go
GOBUILD := $(GO) build
GOCLEAN := $(GO) clean
GOTEST := $(GO) test
GOGET := $(GO) get
GOMOD := $(GO) mod
GOFMT := $(GO) fmt
GOVET := $(GO) vet

# Build tags
BUILD_TAGS :=

.PHONY: all build clean test fmt vet install uninstall run dev help

all: build

build:
	@echo "Building $(BINARY_NAME)..."
	$(GOBUILD) $(LDFLAGS) -tags "$(BUILD_TAGS)" -o $(BINARY_NAME) ./cmd/ssh-manager

build-linux:
	@echo "Building for Linux..."
	GOOS=linux GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -tags "$(BUILD_TAGS)" -o $(BINARY_NAME)-linux-amd64 ./cmd/ssh-manager
	GOOS=linux GOARCH=arm64 $(GOBUILD) $(LDFLAGS) -tags "$(BUILD_TAGS)" -o $(BINARY_NAME)-linux-arm64 ./cmd/ssh-manager

clean:
	@echo "Cleaning..."
	$(GOCLEAN)
	rm -f $(BINARY_NAME) $(BINARY_NAME)-*

test:
	@echo "Running tests..."
	$(GOTEST) -v ./...

fmt:
	@echo "Formatting code..."
	$(GOFMT) ./...

vet:
	@echo "Vetting code..."
	$(GOVET) ./...

lint: fmt vet
	@echo "Linting..."
	@which golangci-lint > /dev/null && golangci-lint run || echo "golangci-lint not installed"

install: build
	@echo "Installing $(BINARY_NAME) to $(BINDIR)..."
	install -d $(BINDIR)
	install -m 755 $(BINARY_NAME) $(BINDIR)/$(BINARY_NAME)
	@echo "Creating directories..."
	install -d $(ETCDIR)
	install -d $(VARDIR)
	install -d $(LOGDIR)
	@echo "Installing config..."
	install -m 644 config.yaml $(ETCDIR)/config.yaml
	@echo "Setting up systemd service..."
	install -d /etc/systemd/system
	install -m 644 deploy/ssh-manager.service /etc/systemd/system/ssh-manager.service
	systemctl daemon-reload
	@echo "Installation complete!"
	@echo "Run 'sudo systemctl enable --now ssh-manager' to start the service"

uninstall:
	@echo "Uninstalling $(BINARY_NAME)..."
	systemctl stop ssh-manager 2>/dev/null || true
	systemctl disable ssh-manager 2>/dev/null || true
	rm -f /etc/systemd/system/ssh-manager.service
	systemctl daemon-reload
	rm -f $(BINDIR)/$(BINARY_NAME)
	@echo "Note: Configuration and data directories preserved at $(ETCDIR) and $(VARDIR)"

run: build
	@echo "Running $(BINARY_NAME)..."
	sudo ./$(BINARY_NAME)

dev:
	@echo "Running in development mode..."
	$(GO) run ./cmd/ssh-manager --config config.yaml

deps:
	@echo "Downloading dependencies..."
	$(GOMOD) download
	$(GOMOD) tidy

generate:
	@echo "Generating code..."
	$(GO) generate ./...

# Cross-compilation targets
build-all: build-linux
	@echo "All builds complete"

# Release
release: clean build-all
	@echo "Creating release archives..."
	mkdir -p release
	tar -czf release/$(BINARY_NAME)-$(VERSION)-linux-amd64.tar.gz $(BINARY_NAME)-linux-amd64
	tar -czf release/$(BINARY_NAME)-$(VERSION)-linux-arm64.tar.gz $(BINARY_NAME)-linux-arm64
	@echo "Release archives created in release/"

# Docker
docker-build:
	docker build -t $(BINARY_NAME):$(VERSION) -t $(BINARY_NAME):latest .

docker-run:
	docker run --rm -it --network host -v /etc/ssh:/etc/ssh:ro -v /home:/home -v /etc/shadow:/etc/shadow:ro $(BINARY_NAME):latest

help:
	@echo "SSH Manager Makefile"
	@echo ""
	@echo "Targets:"
	@echo "  all         - Build the binary (default)"
	@echo "  build       - Build for current platform"
	@echo "  build-linux - Cross-compile for Linux (amd64, arm64)"
	@echo "  build-all   - Build for all platforms"
	@echo "  clean       - Clean build artifacts"
	@echo "  test        - Run tests"
	@echo "  fmt         - Format code"
	@echo "  vet         - Vet code"
	@echo "  lint        - Run linters"
	@echo "  install     - Install to system (requires root)"
	@echo "  uninstall   - Uninstall from system"
	@echo "  run         - Build and run (requires root)"
	@echo "  dev         - Run in development mode"
	@echo "  deps        - Download dependencies"
	@echo "  release     - Create release archives"
	@echo "  docker-build - Build Docker image"
	@echo "  docker-run   - Run Docker container"
	@echo "  help        - Show this help"