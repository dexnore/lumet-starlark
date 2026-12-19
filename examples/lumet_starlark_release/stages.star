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

def build_release(llb):
    """Builds the lumet-starlark release stage mirroring the Dockerfile."""
    xx = llb.image("tonistiigi/xx:" + XX_VERSION)
    src = llb.local("context")

    base = (
        llb.image("golang:" + GO_VERSION + "-alpine" + ALPINE_VERSION)
        .add_env("GOPATH", "/go")
        .add_env("PATH", "/go/bin:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
        .run(llb.args(["apk", "add", "--no-cache", "git", "bash", "file"]))
        .root()
        .file(llb.copy(xx, "/", "/"))
        .dir("/src")
        .add_env("GOFLAGS", "-mod=vendor")
    )

    version_cmd = (
        "PKG=" + PKG + " " +
        "VERSION=$(./hack/detect \"" + DEFAULT_CHANNEL + "\") " +
        "REVISION=$(git rev-parse HEAD)$(if ! git diff --no-ext-diff --quiet --exit-code; then echo .m; fi) " +
        "&& echo \"-X ${PKG}/version.Version=${VERSION} -X ${PKG}/version.Revision=${REVISION} -X ${PKG}/version.Package=${PKG}\" | tee /tmp/.ldflags " +
        "&& echo -n \"${VERSION}\" | tee /tmp/.version"
    )
    build_cmd = (
        version_cmd + " && " +
        "CGO_ENABLED=0 xx-go build -mod=vendor -o /lumet-starlark " +
        "-ldflags \"-d $(cat /tmp/.ldflags)\" " +
        "-tags \"" + DEFAULT_BUILDTAGS + " netgo static_build osusergo\" " +
        "./cmd/lumet-starlark && xx-verify --static /lumet-starlark"
    )
    build = (
        base.run(
            llb.args(["sh", "-c", build_cmd]),
            llb.add_mount("/src", src),
        )
        .root()
    )

    release = llb.scratch().file(
        llb.copy(
            build,
            "/lumet-starlark",
            "/bin/lumet-starlark",
            llb.copy_info(create_dest_path = True),
        )
    )
    return release, RELEASE_LABELS
