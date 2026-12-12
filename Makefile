BUILDKIT_DIR ?= ./third_party/lumet-golang/third_party/buildkit
LUMET_DIR ?= $(shell go list -m -f '{{.Dir}}' github.com/ep0ll/lumet)
STARLARK_DIR := ./starlark/gen

.PHONY: all generate generate-starlark build test vet verify-generated tidy clean

all: build

generate: generate-starlark

generate-starlark:
	test -d "$(BUILDKIT_DIR)/client/llb"
	test -d "$(LUMET_DIR)/instructions"
	go run ./cmd/starlarkgen -src "$(BUILDKIT_DIR)" -pkg ./client/llb/... -base github.com/moby/buildkit/client/llb -out "$(STARLARK_DIR)/llb"
	go run ./cmd/starlarkgen -src "$(LUMET_DIR)" -pkg ./instructions/... -base github.com/ep0ll/lumet/instructions -out "$(STARLARK_DIR)/instructions"
	go run ./cmd/starlarkgen -src "$(LUMET_DIR)" -pkg ./context/... -base github.com/ep0ll/lumet/context -out "$(STARLARK_DIR)/context"

build:
	go build ./...

test:
	go test ./...

vet:
	go vet ./...

verify-generated:
	$(MAKE) generate-starlark
	git diff --exit-code -- starlark/gen

tidy:
	go mod tidy

clean:
	rm -rf "$(STARLARK_DIR)"
