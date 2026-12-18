"""Helpers demonstrating explicit BuildKit source-map overrides."""

def overridden_steps(instructions, llb):
    """Replaces automatic Starlark callsites using with_location and with_constraints."""
    sm = llb.new_source_map(None, "generated-Dockerfile", "dockerfile", b"")

    explicit_loc = instructions.with_location(
        instructions.workdir("/custom/workdir"),
        sm,
        {"start": {"line": 12, "character": 0}, "end": {"line": 12, "character": 24}},
    )

    constraint_loc = sm.location([
        {"start": {"line": 20, "character": 0}, "end": {"line": 20, "character": 18}},
    ])
    explicit_constraint = instructions.with_constraints(
        instructions.label("org.example.mapped", "true"),
        constraint_loc,
    )

    return [explicit_loc, explicit_constraint]
