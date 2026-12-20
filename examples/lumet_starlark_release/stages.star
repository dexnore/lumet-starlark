"""Multi-stage instructions mirroring the lumet-starlark Dockerfile."""

load(
    "config.star",
    "ALPINE_VERSION",
    "DEFAULT_BUILDTAGS",
    "DEFAULT_CHANNEL",
    "GO_VERSION",
    "PKG",
    "RELEASE_LABELS",
    "XX_VERSION",
)

def xx_instructions(instructions):
    """Cross-compilation helper stage (tonistiigi/xx)."""
    return [
        instructions.from_("tonistiigi/xx:" + XX_VERSION, as_="xx"),
    ]

def base_instructions(instructions, xx_stage):
    """Base Go + Alpine stage with xx tools installed."""
    return [
        instructions.from_("golang:" + GO_VERSION + "-alpine" + ALPINE_VERSION, as_="base"),
        instructions.run(instructions.run.exec("apk", "add", "git", "bash")),
        instructions.copy(instructions.copy.src("/"), instructions.copy.dest("/"), from_=xx_stage),
        instructions.workdir("/src"),
        instructions.env_map({"GOFLAGS": "-mod=vendor"}),
    ]

def version_instructions(instructions, base_stage, channel = DEFAULT_CHANNEL):
    """Computes ldflags and version string from git metadata."""
    cmd = (
        "PKG=" + PKG + " " +
        "VERSION=$(./hack/detect \"" + channel + "\") " +
        "REVISION=$(git rev-parse HEAD)$(if ! git diff --no-ext-diff --quiet --exit-code; then echo .m; fi) " +
        "&& echo \"-X ${PKG}/version.Version=${VERSION} -X ${PKG}/version.Revision=${REVISION} -X ${PKG}/version.Package=${PKG}\" | tee /tmp/.ldflags " +
        "&& echo -n \"${VERSION}\" | tee /tmp/.version"
    )
    return [
        instructions.from_stage(base_stage, as_="version"),
        instructions.arg(instructions.arg_default("CHANNEL", channel)),
        instructions.run(
            instructions.run.shell(cmd),
            mounts=[
                instructions.run.bind_mount(".", instructions.run.read_only()),
            ],
        ),
    ]

def build_instructions(instructions, base_stage, version_stage, buildtags = DEFAULT_BUILDTAGS):
    """Statically compiles and verifies /lumet-starlark using xx-go."""
    cmd = (
        "CGO_ENABLED=0 xx-go build -mod=vendor -o /lumet-starlark " +
        "-ldflags \"-d $(cat /tmp/.ldflags)\" " +
        "-tags \"" + buildtags + " netgo static_build osusergo\" " +
        "./cmd/lumet-starlark && xx-verify --static /lumet-starlark"
    )
    return [
        instructions.from_stage(base_stage, as_="build"),
        instructions.run(instructions.run.exec("apk", "add", "--no-cache", "file")),
        instructions.arg(instructions.arg_default("BUILDTAGS", buildtags)),
        instructions.arg(instructions.arg_default("TARGETPLATFORM", "")),
        instructions.run(
            instructions.run.shell(cmd),
            mounts=[
                instructions.run.bind_mount(".", instructions.run.read_only()),
                instructions.run.cache_mount(
                    "/root/.cache",
                    instructions.run.sharing(instructions.run.sharing_shared),
                    instructions.run.cache_id("lumet-starlark-root-cache"),
                ),
                instructions.run.cache_mount(
                    "/go/pkg/mod",
                    instructions.run.sharing(instructions.run.sharing_shared),
                    instructions.run.cache_id("lumet-starlark-mod-cache"),
                ),
                instructions.run.bind_mount(
                    "/tmp/.ldflags",
                    instructions.run.source_path("/tmp/.ldflags"),
                    instructions.run.from_state(version_stage.llb),
                    instructions.run.read_only(),
                ),
            ],
        ),
    ]

def release_instructions(instructions, build_stage):
    """Minimal scratch image containing /bin/lumet-starlark and frontend labels."""
    return [
        instructions.from_scratch(as_="release"),
        instructions.label_map(RELEASE_LABELS),
        instructions.copy(instructions.copy.src("/lumet-starlark"), instructions.copy.dest("/bin/lumet-starlark"), from_=build_stage),
        instructions.entrypoint("/bin/lumet-starlark"),
    ]
