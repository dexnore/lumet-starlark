# Lumet Starlark

The standalone Go implementation of Lumet's Starlark bindings and runtime.
It exposes BuildKit LLB, Lumet context helpers, and Lumet Dockerfile
instructions to Starlark programs.

## What lives here

- `starlark/gen/` — checked-in, generated Starlark wrappers for BuildKit LLB
  and Lumet's `context` and `instructions` packages.
- `starlarkgen/` and `cmd/starlarkgen/` — deterministic Go API-to-Starlark
  binding generator and CLI.
- `starlarkrt/` — Go↔Starlark conversion, reflection, context propagation,
  and external-value support.
- `third_party/lumet-golang/` — pinned third-party submodule. It carries the
  pinned BuildKit Git submodule used as the local generation source.

The reusable Go APIs remain owned by
[ep0ll/lumet](https://github.com/ep0ll/lumet). Generated wrappers import those
APIs using the exact version in `go.mod`; their implementation is not copied
here. The Starlark runtime is native Go and does not require a C ABI, shared
library, or Rust FFI.

## Checkout

The Go module build works with normal Go module downloads. To also check out the
pinned third-party source tree for local binding regeneration:

```sh
git clone https://github.com/ep0ll/lumet-starlark.git
cd lumet-starlark
git submodule update --init --recursive
```

When the submodule is absent, the generation Makefile uses the matching
BuildKit Go module source from the module cache instead.

## Generate and test

The generated files are checked in. Regenerate them from the pinned BuildKit
source and the exact Lumet Go module revision recorded in `go.mod`:

```sh
go mod download
make generate-starlark
go build ./...
go test ./...
go vet ./...
make verify-generated
```

## Use the generated modules

The generated Go packages are under `starlark/gen`. Import the packages you
need and register their `Module` values with a Starlark thread's module loader.
For example, a loader can return `starlark/gen/llb.Module` for the module name
`llb`. The Lumet context and instruction modules follow the same pattern.

## Scope and boundaries

This repository owns the Starlark-facing binding generator and runtime only.
It does not own or duplicate BuildKit, Lumet's reusable frontend helpers, the
Yaegi interpreter, or the Rust SDK. The separate Go C ABI and Rust binding
pipeline is not part of the Starlark execution path.
