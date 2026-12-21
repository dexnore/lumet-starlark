# Architecture

The Starlark integration has three Go-native layers:

1. **Generator** (`starlarkgen`): loads Go package type information with
   `go/packages`, models exported declarations, and emits deterministic
   wrappers for functions, methods, struct fields, defined types, interfaces,
   and aliases.
2. **Runtime** (`starlarkrt`): converts values between Go and Starlark,
   wraps external Go values, exposes exported fields and methods, and carries
   context through Starlark threads and callbacks.
3. **Generated modules** (`starlark/gen`): bind the BuildKit LLB package and
   the reusable Lumet `context` and `instructions` packages to Starlark.

## Dependency ownership

- BuildKit is pinned by the `github.com/moby/buildkit v0.35.1` Go dependency.
  When checked out, the nested BuildKit Git submodule beneath
  `third_party/lumet-golang` is the local generation source; otherwise the
  generator uses the matching Go module cache source.
- Lumet helper implementations are checked out at
  `third_party/lumet`. The root `go.mod` uses a local replace directive for
  this exact submodule commit, so generated wrappers compile against the same
  `context` and `instructions` source used during binding generation.
- `third_party/lumet-golang` is retained as the requested third-party
  interpreter/source repository. Its Yaegi implementation is not part of the
  Starlark runtime; its nested BuildKit submodule provides the source used for
  LLB binding generation.
- `starlarkrt` and `starlarkgen` are owned by this repository and use the
  module path `github.com/dexnore/lumet-starlark`.

There is no Go C ABI in the Starlark execution path. The separate Go C ABI and
Rust binding pipeline is not used to construct or call Starlark values.

## Regeneration

`make generate-starlark` regenerates the three module trees from the pinned
BuildKit and Lumet package sources. Generated files are committed so downstream
consumers do not need to run the generator. CI regenerates the wrappers and
checks that the working tree remains unchanged.

## Instruction source mapping

Generated Lumet instruction builtins return through `starlarkrt.FromGoAt`.
The generated instructions module registers a call-site hook that reads
`thread.CallFrame(1)`, creates a BuildKit `llb.SourceMap` location, and
composes it onto the returned instruction through
`instructions.WithConstraints`. This keeps source attribution attached to
the instruction wrapper rather than to the surrounding build orchestration.
The location range uses Starlark's one-based rune column converted to
BuildKit's zero-based character offset.

The captured location is a default. The Starlark `with_location` decorator, or
`with_constraints` with an explicit `SourceMap.location` option, replaces it
for that instruction. Other constraint options remain scoped to the wrapped
instruction and continue to compose.
