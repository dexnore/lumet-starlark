"""Entrypoint mirroring the lumet-starlark Dockerfile release build.

Expects predeclared modules: instructions, lumet.
"""

load(
    "stages.star",
    "base_instructions",
    "build_instructions",
    "release_instructions",
    "version_instructions",
    "xx_instructions",
)

def main():
    """Builds the lumet-starlark release stage and optionally solves it."""
    c = lumet.client()
    state_opts = [instructions.with_gateway_client(c)] if c != None else []
    xx = instructions.build_stage(xx_instructions(instructions), opts = state_opts)
    base = instructions.build_stage(base_instructions(instructions, xx), opts = state_opts)
    version = instructions.build_stage(version_instructions(instructions, base), opts = state_opts)
    build = instructions.build_stage(build_instructions(instructions, base, version), opts = state_opts)
    release = instructions.build_stage(release_instructions(instructions, build), opts = state_opts)
    if c == None:
        return release

    defn = release.finalize().llb.marshal()
    return c.solve({
        "definition": defn.to_pb(),
    })
