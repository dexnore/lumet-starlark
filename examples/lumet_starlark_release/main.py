"""Entrypoint mirroring the lumet-starlark Dockerfile release build.

Expects predeclared modules: llb, client.
"""

load("stages.star", "build_release")

def main(c = None):
    """Builds the lumet-starlark release stage and solves it."""
    release, _labels = build_release(llb)
    if c == None:
        return release

    defn = release.marshal()
    return c.solve({
        "definition": defn.to_pb(),
    })
