####syntax=ep0ll/lumet-starlark@sha256:5f39d810e6bba64ae0fffb6ce4307c3a4222f2e6ad5063fae770e81af6687367

"""Entrypoint mirroring the lumet-starlark Dockerfile release build.

Expects predeclared modules: instructions, client.
"""

load(
    "stages.star",
    "base_instructions",
    "build_instructions",
    "release_instructions",
    "version_instructions",
    "xx_instructions",
)

def main(c = None):
    """Builds the lumet-starlark release stage and optionally solves it."""
    steps = []
    steps.extend(xx_instructions(instructions))
    steps.extend(base_instructions(instructions))
    steps.extend(version_instructions(instructions))
    steps.extend(build_instructions(instructions))
    steps.extend(release_instructions(instructions))

    stage = instructions.build_stage(steps)
    if c == None:
        return stage

    defn = stage.llb.marshal()
    return c.solve({
        "definition": defn.to_pb(),
    })
