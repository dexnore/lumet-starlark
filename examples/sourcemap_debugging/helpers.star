"""Helpers demonstrating automatic Starlark callsite capture."""

def base_setup(instructions):
    """Each instruction automatically captures its file, line, and column."""
    return [
        instructions.from_("alpine:3.20"),
        instructions.workdir("/app"),
        instructions.env("APP_ENV", "production"),
    ]

def app_steps(instructions):
    """Additional instructions whose locations point to helpers.star."""
    return [
        instructions.copy([".",], "/app/"),
        instructions.run(["sh", "-c", "echo building app"], {}),
    ]
