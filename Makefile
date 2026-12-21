BUILDKIT_SUBMODULE_DIR := ./third_party/lumet-golang/third_party/buildkit
BUILDKIT_DIR ?= $(shell if [ -d "$(BUILDKIT_SUBMODULE_DIR)/client/llb" ]; then printf '%s' "$(BUILDKIT_SUBMODULE_DIR)"; else go list -m -f '{{.Dir}}' github.com/moby/buildkit; fi)
LUMET_DIR ?= ./third_party/lumet
STARLARK_DIR := ./starlark/gen

.PHONY: all generate generate-starlark build test vet verify-generated tidy clean

all: build

generate: generate-starlark

generate-starlark:
	test -d "$(BUILDKIT_DIR)/client/llb"
	test -d "$(BUILDKIT_DIR)/frontend/gateway/client"
	test -d "$(BUILDKIT_DIR)/frontend/gateway/container"
	test -d "$(LUMET_DIR)/instructions"
	go run ./cmd/starlarkgen -src "$(BUILDKIT_DIR)" -pkg ./client/llb/... -base github.com/moby/buildkit/client/llb -out "$(STARLARK_DIR)/llb"
	go run ./cmd/starlarkgen -src "$(BUILDKIT_DIR)" -pkg ./frontend/gateway/client/... -base github.com/moby/buildkit/frontend/gateway/client -out "$(STARLARK_DIR)/gateway/client"
	go run ./cmd/starlarkgen -src "$(BUILDKIT_DIR)" -pkg ./frontend/gateway/container/... -base github.com/moby/buildkit/frontend/gateway/container -out "$(STARLARK_DIR)/gateway/container"
	go run ./cmd/starlarkgen -src "$(LUMET_DIR)" -pkg ./instructions/... -base github.com/dexnore/lumet/instructions -out "$(STARLARK_DIR)/instructions"
	go run ./cmd/starlarkgen -src "$(LUMET_DIR)" -pkg ./context/... -base github.com/dexnore/lumet/context -out "$(STARLARK_DIR)/context"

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
