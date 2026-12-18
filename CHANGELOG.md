# Changelog

All notable changes to `lumet-starlark` will be documented in this file.

## Unreleased

- Added `lumet-starlark` single-binary interpreter with predeclared `llb`, `llbbuild`, `sourceresolver`, `imagemetaresolver`, `instructions`, `context`, and `client` modules.
- Added `starlark/gen/gateway/client` and `starlark/gen/gateway/container` generated packages.
- Fixed default Starlark caller source-location wrapping for BuildKit's sealed `llb.ConstraintsOpt`.
- Added multi-file Starlark examples under `examples/`.
- Added `version` package, `hack/` scripts, multi-stage `Dockerfile`, and GitHub Actions CI.
