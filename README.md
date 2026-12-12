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
- `third_party/lumet-golang/` — pinned submodule used as the third-party
  source anchor for the BuildKit submodule and generation toolchain.

The reusable Go APIs remain owned by
[ep0ll/lumet](https://github.com/ep0ll/lumet). The generated wrappers import
those APIs as a Go module dependency; their implementation is not copied here.
The Starlark runtime itself remains native Go and does not require a C ABI,
shared library, or Rust FFI.

## Checkout

Clone with submodules because the pinned BuildKit source is nested beneath the
lumet-golang submodule:

```sh
git clone --recurse-submodules https://github.com/ep0ll/lumet-starlark.git
cd lumet-starlark
# For an existing checkout:
git submodule update --init --recursive
```

## Generate and test

The generated files are checked in. Regenerate them from the pinned BuildKit
source and the exact Lumet Go module revision recorded in `go.mod`:

```sh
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
Yaegi interpreter, or the Rust SDK. The Go C ABI generation in the Lumet/Rust
integration remains a separate concern and is intentionally not part of this
Starlark module.
