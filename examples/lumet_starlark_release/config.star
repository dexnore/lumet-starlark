"""Build arguments and OCI labels for the lumet-starlark release build."""

GO_VERSION = "1.27"
ALPINE_VERSION = "3.25"
XX_VERSION = "1.6.1"

PKG = "github.com/dexnore/lumet-starlark"
DEFAULT_CHANNEL = ""
DEFAULT_BUILDTAGS = ""

RELEASE_LABELS = {
    "moby.buildkit.frontend.network.none": "true",
    "moby.buildkit.frontend.caps": "moby.buildkit.frontend.inputs,moby.buildkit.frontend.subrequests,moby.buildkit.frontend.contexts",
}
