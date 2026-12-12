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

- BuildKit source is pinned transitively by the
  `third_party/lumet-golang` submodule, which pins BuildKit as its own nested
  submodule. The root `go.mod` replaces `github.com/moby/buildkit` with that
  checkout so generated wrappers and dependencies resolve against one source
  revision.
- Lumet frontend helper implementations remain in
  `github.com/ep0ll/lumet`; this repository consumes the immutable revision
  declared in `go.mod`.
- `starlarkrt` and `starlarkgen` are owned by this repository and use the
  module path `github.com/ep0ll/lumet-starlark`.

There is no Go C ABI in the Starlark execution path. The separate Go C ABI and
Rust binding pipeline is not used to construct or call Starlark values.

## Regeneration

`make generate-starlark` regenerates the three module trees from the pinned
BuildKit and Lumet package sources. Generated files are committed so downstream
consumers do not need to run the generator. CI regenerates the wrappers and
checks that the working tree remains unchanged.
