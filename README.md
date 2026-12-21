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
- `third_party/lumet/` — pinned source for the reusable Lumet Go APIs that
  the generated Starlark wrappers call.
- `third_party/lumet-golang/` — pinned third-party submodule from which the
  nested BuildKit source submodule is used for local generation.

The generated wrappers depend on Lumet's ordinary Go APIs; those APIs remain
owned by [dexnore/lumet](https://github.com/dexnore/lumet), not reimplemented here.
The Starlark runtime is native Go and does not require a C ABI, shared library,
or Rust FFI.

## Checkout

Both source repositories are recorded as Git submodules. The
`lumet-golang` repository is private, so recursive checkout requires access
to it.

```sh
git clone --recurse-submodules https://github.com/dexnore/lumet-starlark.git
cd lumet-starlark
# For an existing checkout:
git submodule update --init --recursive
```

BuildKit itself is also available through the pinned Go module version when
the nested BuildKit submodule is not initialized.

## Generate and test

The generated files are checked in. Regenerate them from the pinned BuildKit
and Lumet source revisions:

```sh
go mod download
make generate-starlark
go build ./...
go test ./...
go vet ./...
make verify-generated
```

## Starlark instruction source locations

Every generated binding that returns a Lumet `instructions.Instruction` captures
its Starlark caller before the builtin returns. The runtime reads
`thread.CallFrame(1)` (the caller of the generated builtin), converts its
filename, line, and column into a BuildKit `llb.SourceMap` location, and wraps
the instruction with `instructions.WithConstraints`. This is automatic for
`COPY`, `ADD`, `RUN`, `FROM`, `WORKDIR`, and the other instruction
constructors; Starlark programs do not need to supply parser ranges manually.

The automatic location is a default, not a hard-coded value. To replace it,
use `instructions.with_location(instr, source_map, ranges)`, or pass
`source_map.location(ranges)` (from the `llb` module) to
`instructions.with_constraints(instr, ...)`. An explicit source-location
option replaces the captured callsite for the wrapped instruction, while
ordinary LLB constraints continue to compose. The decorator itself preserves
the wrapped instruction's location instead of adding a second decorator-call
location.

## Use the generated modules

The generated Go packages are under `starlark/gen`. Import the packages you
need and register their `Module` values with a Starlark thread's module loader.
For example, a loader can return `starlark/gen/llb.Module` for the module name
`llb`. The Lumet context and instruction modules follow the same pattern.

## Scope and boundaries

This repository owns the Starlark-facing binding generator, generated modules,
and runtime. It does not own or duplicate BuildKit, Lumet's reusable frontend
helpers, the Yaegi interpreter, or the Rust SDK. The separate Go C ABI and
Rust binding pipeline is not part of the Starlark execution path.
