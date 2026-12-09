# Build stage
FROM golang:1.23-alpine AS builder

WORKDIR /app

# Install build dependencies
RUN apk add --no-cache git make gcc musl-dev sqlite-dev

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build binary
RUN CGO_ENABLED=1 GOOS=linux go build -ldflags "-s -w" -o ssh-manager ./cmd/ssh-manager

# Final stage
FROM alpine:3.20

# Install runtime dependencies
RUN apk add --no-cache \
    ca-certificates \
    sqlite-libs \
    iptables \
    ip6tables \
    shadow \
    openssh-server \
    vnstat \
    tzdata \
    && rm -rf /var/cache/apk/*

# Create ssh-manager user and group
RUN addgroup -g 1000 ssh-manager && \
    adduser -D -u 1000 -G ssh-manager -s /bin/bash ssh-manager

# Create directories
RUN mkdir -p /etc/ssh-manager /var/lib/ssh-manager /var/log/ssh-manager /home && \
    chown -R ssh-manager:ssh-manager /etc/ssh-manager /var/lib/ssh-manager /var/log/ssh-manager

# Copy binary
COPY --from=builder /app/ssh-manager /usr/local/bin/ssh-manager

# Copy config
COPY config.yaml /etc/ssh-manager/config.yaml

# Copy systemd service (for reference)
COPY deploy/ssh-manager.service /etc/ssh-manager/ssh-manager.service

# Expose SSH port
EXPOSE 22

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD ssh-manager cli list || exit 1

# Run as root (required for user management)
USER root

# Entry point
ENTRYPOINT ["ssh-manager"]
CMD ["--config", "/etc/ssh-manager/config.yaml"]