"""Entrypoint for the multi-stage Go microservice example.

Expects predeclared modules: lumet, buildkit.
"""

load("builder.star", "builder_instructions")
load("runtime.star", "runtime_instructions")

instructions = lumet.instructions

def main():
    """Builds the Go service stage and optionally solves it via gateway client."""
    steps = []
    steps.extend(builder_instructions(instructions))
    steps.extend(runtime_instructions(instructions))

    stage = instructions.build_stage(steps)
    c = lumet.client()
    if c == None:
        return stage

    defn = stage.LLB.marshal()
    return c.solve({
        "definition": defn.to_pb(),
    })
