"""Entrypoint mirroring the lumet-starlark Dockerfile release build.

Expects predeclared modules: lumet.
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
    """Returns the lumet-starlark release build stage."""
    instructions = lumet.instructions
    xx = instructions.build_stage(xx_instructions(instructions))
    base = instructions.build_stage(base_instructions(instructions, xx))
    version = instructions.build_stage(version_instructions(instructions, base))
    build = instructions.build_stage(build_instructions(instructions, base, version))
    return instructions.build_stage(release_instructions(instructions, build))
