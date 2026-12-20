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
        instructions.from_("tonistiigi/xx:" + XX_VERSION, {"as_": "xx"}),
    ]

def base_instructions(instructions, xx_stage):
    """Base Go + Alpine stage with xx tools installed."""
    return [
        instructions.from_("golang:" + GO_VERSION + "-alpine" + ALPINE_VERSION, {"as_": "base"}),
        instructions.run({"args": ["apk", "add", "git", "bash"]}, {}),
        instructions.copy({"paths": ["/"]}, "/", {"from_state": xx_stage.llb}),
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
        instructions.from_stage(base_stage, {"as_": "version"}),
        instructions.arg(instructions.arg_default("CHANNEL", channel)),
        instructions.run(
            {"args": [cmd], "prepend_shell": True},
            {
                "mounts": [
                    {
                        "type": "bind",
                        "target": ".",
                        "read_only": True,
                    },
                ],
            },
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
        instructions.from_stage(base_stage, {"as_": "build"}),
        instructions.run({"args": ["apk", "add", "--no-cache", "file"]}, {}),
        instructions.arg(instructions.arg_default("BUILDTAGS", buildtags)),
        instructions.arg(instructions.arg_default("TARGETPLATFORM", "")),
        instructions.run(
            {"args": [cmd], "prepend_shell": True},
            {
                "mounts": [
                    {
                        "type": "bind",
                        "target": ".",
                        "read_only": True,
                    },
                    {
                        "type": "cache",
                        "target": "/root/.cache",
                        "cache_sharing": "shared",
                        "cache_id": "lumet-starlark-root-cache",
                    },
                    {
                        "type": "cache",
                        "target": "/go/pkg/mod",
                        "cache_sharing": "shared",
                        "cache_id": "lumet-starlark-mod-cache",
                    },
                    {
                        "type": "bind",
                        "source": "/tmp/.ldflags",
                        "target": "/tmp/.ldflags",
                        "from_state": version_stage.llb,
                        "read_only": True,
                    },
                ],
            },
        ),
    ]

def release_instructions(instructions, build_stage):
    """Minimal scratch image containing /bin/lumet-starlark and frontend labels."""
    return [
        instructions.from_scratch({"as_": "release"}),
        instructions.label_map(RELEASE_LABELS),
        instructions.copy({"paths": ["/lumet-starlark"]}, "/bin/lumet-starlark", {"from_state": build_stage.llb}),
        instructions.entrypoint("/bin/lumet-starlark"),
    ]
