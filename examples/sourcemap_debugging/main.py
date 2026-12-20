"""Entrypoint demonstrating automatic and overridden BuildKit source maps.

Expects predeclared modules: lumet, buildkit.
"""

load("helpers.star", "app_steps", "base_setup")
load("overrides.star", "overridden_steps")

instructions = lumet.instructions
llb = buildkit.client.llb

def main():
    """Builds a stage mixing automatic Starlark locations and explicit overrides."""
    steps = []
    steps.extend(base_setup(instructions))
    steps.extend(app_steps(instructions))
    steps.extend(overridden_steps(instructions, llb))

    stage = instructions.build_stage(steps)
    defn = stage.LLB.marshal()
    c = lumet.client()
    if c == None:
        return defn

    return c.solve({
        "definition": defn.to_pb(),
    })
