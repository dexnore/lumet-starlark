"""Shared configuration for the Go microservice build."""

GO_IMAGE = "golang:1.23-alpine"
RUNTIME_IMAGE = "alpine:3.20"
APP_DIR = "/src"
BINARY_PATH = "/out/server"
SERVICE_PORT = "8080/tcp"

DEFAULT_LABELS = {
    "org.opencontainers.image.title": "go-service",
    "org.opencontainers.image.source": "https://github.com/example/go-service",
    "org.opencontainers.image.description": "Multi-stage Go microservice built with lumet-starlark",
}

DEFAULT_ENV = {
    "CGO_ENABLED": "0",
    "GOOS": "linux",
    "GOARCH": "amd64",
}
