# Lumet Starlark

## Introduction

**Lumet Starlark** (`dexnore/lumet-starlark`) is a native Go BuildKit frontend powered by [Starlark](https://github.com/google/starlark-go). Instead of squeezing conditionals, loops, matrix builds, and shared logic into static Dockerfiles, you define container image builds in clean, deterministic Starlark code backed by BuildKit LLB and Lumet's reusable Go build APIs.

It exposes Dockerfile-equivalent instructions (`lumet.instructions`), context helpers (`lumet.context`), direct BuildKit LLB graphs (`buildkit.client.llb`), and gateway APIs (`buildkit.gateway`) directly to Starlark.

### Key features

- **Dockerfile familiarity with real language ergonomics** — functions, conditionals, loops, lists, dicts, and reusable modules
- **Modular builds via `load()`** — split config, helpers, and stages cleanly across `.star` files
- **Concurrent dependency resolution** — BuildKit executes independent stages and LLB branches in parallel
- **Efficient instruction & mount caching** — bind, cache, tmpfs, secret, and SSH mounts
- **Direct BuildKit LLB access** — drop down to `image`, `local`, `git`, `http`, `oci_layout`, `scratch`, `merge`, `diff`, `run`, and `file`
- **Automatic source maps** — every instruction captures its Starlark file, line, and column into `llb.SourceMap`
- **Deterministic execution** — Starlark forbids arbitrary host filesystem or network syscalls during script evaluation
- **BuildKit subrequests** — built-in support for `outline`, `convert_llb`, `list_targets`, and `lint`
- **Multi-platform & reproducible builds** — native `platform`, `with_build_platform`, and `with_epoch` support
- **Multiple output formats** — push container images, load locally into Docker, or export artifacts to disk

## Installation

Lumet Starlark does not require a separate installation. It is distributed as a **BuildKit frontend** (`dexnore/lumet-starlark`), so you only need one of the following:

### Option 1: Using Docker (recommended for most users)

- Install [Docker](https://docs.docker.com/get-docker/) with BuildKit / Buildx support.
- Enable BuildKit:

```bash
export DOCKER_BUILDKIT=1
```

Now `docker buildx build` can consume Lumet Starlark files directly.

### Option 2: Using BuildKit directly (`buildctl`)

- Install [BuildKit](https://github.com/moby/buildkit).
- Start the BuildKit daemon (locally or in a container):

```bash
buildkitd
```

- Use `buildctl` to build with Lumet Starlark:

```bash
buildctl build \
  --frontend=gateway.v0 \
  --opt source=dexnore/lumet-starlark \
  --opt filename=main.py \
  --local context=. \
  --local dockerfile=.
```

### Option 3: Local CLI (from source)

```bash
git clone --recurse-submodules https://github.com/dexnore/lumet-starlark.git
cd lumet-starlark
go build -o lumet-starlark ./cmd/lumet-starlark
./lumet-starlark -version
```

## Usage

To start using Lumet Starlark in your project:

### 1. Add the syntax directive

At the top of your `main.py`, declare the Lumet Starlark frontend:

```python
# syntax=dexnore/lumet-starlark
```

This tells Docker and BuildKit to evaluate the file with `dexnore/lumet-starlark`. For reproducible CI builds, pin a version tag or digest:

```python
# syntax=dexnore/lumet-starlark:<version>
# or
# syntax=dexnore/lumet-starlark@sha256:<digest>
```

### 2. Write `main.py`

Every entrypoint defines a `main()` function returning `*instructions.State`, `[]instructions.Instruction`, `llb.State`, or `*client.Result`:

```python
# syntax=dexnore/lumet-starlark

instructions = lumet.instructions

def main():
    run = instructions.run
    copy = instructions.copy

    builder = instructions.build_stage([
        instructions.from_("golang:1.27-alpine3.25", as_="builder"),
        instructions.workdir("/src"),
        instructions.run(
            run.shell("CGO_ENABLED=0 go build -o /out/app ./cmd/app"),
            mounts=[
                run.bind_mount(".", run.read_only()),
                run.cache_mount(
                    "/go/pkg/mod",
                    run.cache_id("go-mod-cache"),
                    run.sharing(run.sharing_shared),
                ),
            ],
        ),
    ])

    return instructions.build_stage([
        instructions.from_scratch(as_="release"),
        instructions.copy(
            copy.src("/out/app"),
            copy.dest("/app"),
            from_state=builder.llb,
        ),
        instructions.entrypoint("/app"),
    ])
```

### 3. Build an image

With Docker (`docker buildx build`):

```bash
# Basic build (reads # syntax=dexnore/lumet-starlark from line 1)
docker buildx build -f main.py -t myapp:latest --load .

# Override frontend without editing main.py
docker buildx build \
  --build-arg BUILDKIT_SYNTAX=dexnore/lumet-starlark \
  -f main.py \
  -t myapp:latest \
  --load \
  .

# Custom entrypoint, build args, target, multi-platform, secrets, SSH, named contexts
docker buildx build \
  -f build/release.star \
  --target release \
  --platform linux/amd64,linux/arm64 \
  --build-arg CHANNEL=stable \
  --secret id=npm_token,env=NPM_TOKEN \
  --ssh default \
  --build-context config=./deploy/config \
  -t ghcr.io/your-org/myapp:latest \
  --push \
  .

# Subrequests
docker buildx build -f main.py --check .
docker buildx build -f main.py --print=outline .
docker buildx build -f main.py --print=targets .
```

With BuildKit directly (`buildctl build`):

```bash
# Basic build
buildctl build \
  --frontend=gateway.v0 \
  --opt source=dexnore/lumet-starlark \
  --opt filename=main.py \
  --local context=. \
  --local dockerfile=. \
  --output type=image,name=myapp:latest

# Push multi-platform image to a registry
buildctl build \
  --frontend=gateway.v0 \
  --opt source=dexnore/lumet-starlark \
  --opt filename=main.py \
  --opt platform=linux/amd64,linux/arm64 \
  --local context=. \
  --local dockerfile=. \
  --output type=image,name=ghcr.io/your-org/myapp:latest,push=true

# Export compiled artifacts to a local directory
buildctl build \
  --frontend=gateway.v0 \
  --opt source=dexnore/lumet-starlark \
  --opt filename=main.py \
  --local context=. \
  --local dockerfile=. \
  --output type=local,dest=./dist

# Build args, target, resolve mode, named contexts, secrets, and SSH
buildctl build \
  --frontend=gateway.v0 \
  --opt source=dexnore/lumet-starlark \
  --opt filename=build/main.py \
  --opt target=release \
  --opt build-arg:CHANNEL=stable \
  --opt image-resolve-mode=prefer-local \
  --opt context:config=local:config \
  --local config=./deploy/config \
  --secret id=npm_token,env=NPM_TOKEN \
  --ssh default \
  --local context=. \
  --local dockerfile=. \
  --output type=image,name=myapp:latest

# Subrequests via requestid
buildctl build \
  --frontend=gateway.v0 \
  --opt source=dexnore/lumet-starlark \
  --opt filename=main.py \
  --opt requestid=frontend.outline \
  --local context=. \
  --local dockerfile=.
```

### 4. Local CLI evaluation

Run `lumet-starlark` locally without starting a BuildKit session:

```bash
./lumet-starlark -file examples/lumet_starlark_release/main.py
./lumet-starlark -file main.py -call-main=false
./lumet-starlark -version
```

In local mode, `lumet.client()` and `lumet.source_resolver()` return `None`, and `lumet.image_meta_resolver()` falls back to `imagemetaresolver.Default()`.

## Predeclared modules

Every Starlark file evaluated by `lumet-starlark` automatically receives two predeclared top-level modules:

- **`lumet`** — `client()`, `image_meta_resolver()`, `source_resolver()`, `lumet.instructions`, `lumet.context`
- **`buildkit`** — `buildkit.client.llb` (plus `imagemetaresolver`, `sourceresolver`, `llbbuild`), `buildkit.gateway.client`, `buildkit.gateway.container`

```python
instructions = lumet.instructions
llb = buildkit.client.llb
ctx = lumet.context
```

## Instructions

`lumet.instructions` mirrors Dockerfile instructions as composable Starlark functions. Every instruction automatically records its Starlark caller file, line, and column into BuildKit's `llb.SourceMap`.

| Dockerfile | Starlark | Description |
| --- | --- | --- |
| `FROM image [AS name]` | [`from_`](#from) | Start a stage from a container image or named context. |
| `FROM scratch` | [`from_scratch`](#from) | Start a stage from an empty root filesystem. |
| `FROM stage` | [`from_stage`](#from) | Branch a new stage from an existing `*instructions.State`. |
| `RUN` | [`run`](#run) | Execute commands or inline scripts with mounts, network, and security options. |
| `COPY` | [`copy`](#copy-and-add) | Copy local files, stage outputs, or inline generated files. |
| `ADD` | [`add`](#copy-and-add) | Add local/remote files with optional checksum, Git dir, or archive unpacking. |
| `ENV` | [`env` / `env_map` / `unset_env`](#env-and-arg) | Set, merge, or unset environment variables. |
| `ARG` | [`arg` / `global_arg`](#env-and-arg) | Declare stage-scoped or global build arguments. |
| `WORKDIR` | `workdir(dir, opts?)` | Set working directory for subsequent instructions and runtime. |
| `USER` | `user(user)` | Set default user/group for subsequent steps and container startup. |
| `CMD` | `cmd(...)` / `cmd_shell(cmd)` | Set default arguments/command in exec or shell form. |
| `ENTRYPOINT` | `entrypoint(...)` / `entrypoint_shell(cmd)` | Set fixed container executable in exec or shell form. |
| `SHELL` | `shell(...)` | Override the default shell for shell-form commands. |
| `EXPOSE` | `expose(...)` | Document listening ports (e.g. `"8080/tcp"`). |
| `LABEL` | `label(...)` / `label_map(m)` / `unset_label(...)` | Add or remove OCI image metadata labels. |
| `VOLUME` | `volume(...)` / `unset_volume(...)` | Declare or remove external mount points. |
| `HEALTHCHECK` | `healthcheck(...)` / `healthcheck_none()` | Configure or disable container health checks. |
| `STOPSIGNAL` | `stop_signal(sig)` | Set the signal sent to stop the container (e.g. `"SIGTERM"`). |
| `ONBUILD` | `onbuild(expr)` / `onbuild_instr(desc, instr)` | Add trigger instructions executed by downstream builds. |
| `MAINTAINER` | `maintainer(name)` | Set legacy `MAINTAINER` metadata. |

## `from`

Initialize a build stage from a container image, an empty `scratch` filesystem, or another stage. Note the trailing underscore on `from_` because `from` is a reserved keyword in Starlark.

### Syntax

```python
instructions.from_(image, opts?, as_=?, platform=?, reset=?, resolve_mode=?, image_opts=?, constraints=?)
instructions.from_scratch(opts?, as_=?, platform=?, reset=?, resolve_mode=?, image_opts=?, constraints=?)
instructions.from_stage(base, opts?, as_=?, platform=?, reset=?, resolve_mode=?, image_opts=?, constraints=?)
```

### Options

| Option | Type | Description |
| --- | --- | --- |
| `as_` | `string` | Stage name (equivalent to `FROM ... AS <name>`). |
| `platform` | `*specs.Platform` | Target OCI platform (e.g. `llb.linux_amd64`, `llb.linux_arm64`). |
| `reset` | `[]from.ResetKey` | Clears inherited metadata (`reset_cmd`, `reset_entrypoint`, `reset_env`, `reset_expose`, `reset_healthcheck`, `reset_label`, `reset_onbuild`, `reset_shell`, `reset_stop_signal`, `reset_user`, `reset_volume`, `reset_workdir`). |
| `resolve_mode` | `llb.ResolveMode` | `llb.resolve_mode_default`, `llb.resolve_mode_force_pull`, or `llb.resolve_mode_prefer_local`. |
| `image_opts` | `[]llb.ImageOption` | Additional BuildKit image options. |
| `constraints` | `[]llb.ConstraintsOpt` | BuildKit constraints scoped to this `FROM` step. |

### Example

```python
instructions = lumet.instructions
from_ = instructions.from_

base = instructions.build_stage([
    instructions.from_("golang:1.27-alpine3.25", as_="base"),
    instructions.workdir("/src"),
])

build = instructions.build_stage([
    instructions.from_stage(base, as_="build", reset=[from_.reset_label, from_.reset_cmd]),
    instructions.run(instructions.run.shell("go build -o /out/app ./cmd/app")),
])
```

## `run`

`instructions.run` is a callable module: invoke it directly to create a `RUN` instruction, and access `instructions.run.*` for command builders, mount builders, and mode constants.

### Syntax

```python
instructions.run(
    cmd,
    opts?,
    mounts=?,
    network=?,
    security=?,
    devices=?,
    ignore_cache=?,
    custom_name=?,
    constraints=?,
)
```

### Command builders

- **`run.exec(args...)`** — exec form without a shell wrapper (recommended for package managers and simple CLIs)
- **`run.shell(cmd)`** — shell form supporting pipes, redirections, `&&`, and variable expansion
- **`run.script_string(name, script)`** — inline multi-line script (equivalent to Dockerfile heredocs)
- **`run.script(name, reader)`** — executes a script from an `io.Reader`

### Mount builders

Mounted files, caches, secrets, and SSH sockets are **never** committed to the final image layer:

- **`run.bind_mount(target, opts...)`** — mount context or stage files (`run.from_`, `run.from_state`, `run.source_path`, `run.read_only`)
- **`run.cache_mount(target, opts...)`** — persistent cache (`run.cache_id`, `run.sharing`: `sharing_shared`, `sharing_private`, `sharing_locked`)
- **`run.tmpfs_mount(target, opts...)`** — ephemeral memory mount (`run.size_limit`)
- **`run.secret_mount(id, opts...)`** — mount BuildKit secret (`run.target`, `run.env`, `run.required`)
- **`run.ssh_mount(opts...)`** — forward SSH agent socket (`run.target`, `run.required`)

### Network & security modes

- **Network:** `run.network_default`, `run.network_none`, `run.network_host`
- **Security:** `run.security_sandbox`, `run.security_insecure`

### Example

```python
run = instructions.run

instructions.run(
    run.shell("go build -o /out/app ./cmd/app"),
    mounts=[
        run.bind_mount(".", run.read_only()),
        run.cache_mount(
            "/go/pkg/mod",
            run.cache_id("go-mod-cache"),
            run.sharing(run.sharing_shared),
        ),
        run.bind_mount(
            "/tmp/.ldflags",
            run.source_path("/tmp/.ldflags"),
            run.from_state(version_stage.llb),
            run.read_only(),
        ),
    ],
    network=run.network_none,
    custom_name="[build] compile app binary",
)
```

## `copy` and `add`

Both `instructions.copy` and `instructions.add` are callable modules sharing the same source and inline file helpers (`src`, `dest`, `string`, `bytes`, `reader`, `expand_reader`, `inline_source`, `merge`).

### Syntax

```python
instructions.copy(src, dest, opts?, from_=?, from_state=?, chown=?, chmod=?, link=?, exclude=?, parents=?, constraints=?)
instructions.add(src, dest, opts?, chown=?, chmod=?, link=?, exclude=?, keep_git_dir=?, checksum=?, unpack=?, constraints=?)
```

### Example

```python
copy = instructions.copy

# Cross-stage binary copy with non-root ownership and linked layer
instructions.copy(
    copy.src("/out/app"),
    copy.dest("/usr/local/bin/app"),
    from_state=build_stage.llb,
    chown="65532:65532",
    chmod="0755",
    link=True,
)

# Inline generated config file
instructions.copy(
    copy.string("app.toml", "log_level = 'info'\n"),
    copy.dest("/etc/app/app.toml"),
    chmod="0644",
)
```

## `env` and `arg`

- **`ENV`** persists into the final image config and affects downstream `RUN` cache keys (`env_map(dict)`, `env(pair(k, v)...)`, `unset_env(keys...)`).
- **`ARG`** is build-time only and can be overridden via `--build-arg` (`global_arg(...)`, `arg(...)`, `arg_def(name)`, `arg_default(name, value)`).

```python
instructions.global_arg(instructions.arg_default("GO_VERSION", "1.27"))
instructions.arg(instructions.arg_default("CHANNEL", "stable"))
instructions.env_map({"CGO_ENABLED": "0", "GOFLAGS": "-mod=vendor"})
```

> **Note:** Never pass secrets through `ARG` or `ENV`. Use `instructions.run.secret_mount(...)`.

## `build_stage` and state options

`instructions.build_stage(instrs, opts...)` evaluates instructions sequentially and returns a `*instructions.State` (exposing `.llb`, `.finalize()`, `.marshal()`, `.image`, `.env`, `.labels`, `.stage_name`, `.stages`, `.clone()`, and `.expand(...)`).

Common `with_*` options:

- **Platform & reproducibility:** `with_platform`, `with_build_platform`, `with_epoch`, `with_llb_caps`
- **Context & resolution:** `with_build_context`, `with_build_args`, `with_gateway_client`, `with_context_resolver`, `with_image_meta_resolver`, `with_disable_onbuild`
- **Caching & runtime defaults:** `with_cache_id_namespace`, `with_ignore_cache`, `with_hostname`, `with_network_mode`, `with_labels`, `with_shm_size`, `with_extra_hosts`, `with_ulimits`, `with_devices`, `with_cgroup_parent`, `with_linux_resources`

## Direct LLB (`buildkit.client.llb`)

Bypass `lumet.instructions` entirely or mix both APIs freely (`stage.llb` works anywhere an `llb.State` is expected):

```python
# syntax=dexnore/lumet-starlark

llb = buildkit.client.llb

def main():
    base = llb.image("golang:1.27-alpine3.25").dir("/src")
    src = llb.local("context", llb.exclude_patterns([".git"]))

    exec_state = base.run(
        llb.args(["go", "build", "-o", "/out/app", "./cmd/app"]),
        llb.with_custom_name("[build] compile app"),
    )
    exec_state.add_mount("/src", src, llb.readonly)
    exec_state.add_mount(
        "/go/pkg/mod",
        llb.scratch(),
        llb.as_persistent_cache_dir("go-mod", llb.cache_mount_shared),
    )

    return exec_state.add_mount("/out", llb.scratch())
```

Additional LLB submodules: `llb.imagemetaresolver`, `llb.sourceresolver`, and `llb.llbbuild`.

## Subrequests (`instructions.subrequests`)

Respond to BuildKit inspection and lint requests directly in `main(c)`:

```python
instructions = lumet.instructions
subrequests = instructions.subrequests

def main(c):
    stage = instructions.build_stage([
        instructions.from_("alpine:3.25", as_="runtime"),
        instructions.workdir("/app"),
    ])

    req_id = c.build_opts().opts.get("requestid", "")
    if req_id == "frontend.outline":
        return subrequests.outline(stage)
    if req_id == "frontend.targets":
        return subrequests.list_targets(stage)
    if req_id == "frontend.lint":
        return subrequests.lint(stage)
    if req_id == "frontend.llb":
        return subrequests.convert_llb(stage)

    return stage
```

## Modular builds with `load()`

Split constants, helpers, and stage factories across `.star` files:

```text
my-service/
├── main.py         # # syntax=dexnore/lumet-starlark + main() entrypoint
├── config.star     # Shared constants, versions, labels, env maps
├── builder.star    # Build stage instruction builders
└── runtime.star    # Runtime stage instruction builders
```

`load()` resolves paths relative to the calling file's directory (or from the `dockerfile` context root when prefixed with `/`), caches loaded modules per thread, and injects `lumet` and `buildkit` into every loaded file. See [`examples/`](examples/) for complete multi-file examples (`lumet_starlark_release`, `go_service`, `multi_platform_llb`, `sourcemap_debugging`).

## Automatic source locations

Every generated binding that returns a Lumet `instructions.Instruction` automatically captures its Starlark caller before returning. The runtime reads `thread.CallFrame(1)`, converts its filename, line, and column into a BuildKit `llb.SourceMap` location, and wraps the instruction with `instructions.WithConstraints`.

To override the automatic location, use `instructions.with_location(instr, source_map, ranges)`, or pass `source_map.location(ranges)` (from `buildkit.client.llb`) to `instructions.with_constraints(instr, ...)`. Ordinary non-location constraints continue to compose without losing the captured callsite.

## Embedding in Go

```go
import (
	"github.com/dexnore/lumet-starlark/starlark/buildkit"
	"github.com/dexnore/lumet-starlark/starlark/lumet"
	"go.starlark.net/starlark"
)

predeclared := starlark.StringDict{
	"lumet":    lumet.Module,
	"buildkit": buildkit.Module,
}
```

## What lives here

- `cmd/lumet-starlark/` — CLI and BuildKit gRPC gateway frontend entrypoint.
- `frontend/` — BuildKit frontend request handling, `# syntax=` detection, and `SourceMap` integration.
- `starlark/` — Top-level `lumet` and `buildkit` Starlark module definitions.
- `starlark/gen/` — Checked-in, generated Starlark wrappers for BuildKit LLB, gateway, and Lumet's `context` and `instructions` packages.
- `starlarkgen/` and `cmd/starlarkgen/` — Deterministic Go API-to-Starlark binding generator and CLI.
- `starlarkrt/` — Go↔Starlark conversion, reflection, context propagation, and external-value support.
- `third_party/lumet/` — Pinned source for the reusable Lumet Go APIs that the generated Starlark wrappers call.
- `third_party/lumet-golang/` — Pinned third-party submodule whose nested BuildKit submodule is used for local generation.

## Checkout, generate, and test

Both source repositories are recorded as Git submodules. `lumet-golang` is private, so recursive checkout requires access to it.

```bash
git clone --recurse-submodules https://github.com/dexnore/lumet-starlark.git
cd lumet-starlark
# For an existing checkout:
git submodule update --init --recursive
```

BuildKit is also available through the pinned Go module version when the nested BuildKit submodule is not initialized. Regenerate and verify the checked-in wrappers with:

```bash
go mod download
make generate-starlark
go build ./...
go test ./...
go vet ./...
make verify-generated
```

## Scope and boundaries

This repository owns the Starlark-facing binding generator, generated modules, runtime, and frontend entrypoint. Reusable BuildKit frontend helpers remain owned by [dexnore/lumet](https://github.com/dexnore/lumet).
