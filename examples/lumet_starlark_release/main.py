"""Entrypoint mirroring the lumet-starlark Dockerfile release build.

Expects predeclared modules: instructions.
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
    """Returns the lumet-starlark release build instructions."""
    xx = xx_instructions(instructions)
    base = base_instructions(instructions, xx)
    version = version_instructions(instructions, base)
    build = build_instructions(instructions, base, version)
    return release_instructions(instructions, build)
