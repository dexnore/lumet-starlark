# Contributing to lumet-starlark

Thank you for contributing to `lumet-starlark`!

## Development setup

1. Clone with submodules:
   ```sh
   git clone --recursive https://github.com/dexnore/lumet-starlark.git
   ```
2. Regenerate Starlark bindings when upstream BuildKit or Lumet changes:
   ```sh
   make generate
   ```
3. Run checks:
   ```sh
   go build ./cmd/lumet-starlark ./cmd/starlarkgen
   go test ./starlark/gen/instructions/... ./starlarkrt/...
   ```

## Pull requests

- Keep changes focused and well-tested.
- If you modify `starlarkgen/`, regenerate affected packages under `starlark/gen/`.
- Include clear commit messages describing the change and why it is needed.
