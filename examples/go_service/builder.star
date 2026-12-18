"""Builder stage for compiling the Go binary."""

load("config.star", "APP_DIR", "BINARY_PATH", "DEFAULT_ENV", "GO_IMAGE")

def builder_instructions(instructions):
    """Returns instructions that compile the Go service."""
    return [
        instructions.from_(GO_IMAGE),
        instructions.workdir(APP_DIR),
        instructions.env_map(DEFAULT_ENV),
        instructions.copy(["go.mod", "go.sum"], APP_DIR + "/"),
        instructions.run(["go", "mod", "download"], {}),
        instructions.copy(["."], APP_DIR + "/"),
        instructions.run(
            ["go", "build", "-trimpath", "-ldflags=-s -w", "-o", BINARY_PATH, "./cmd/server"],
            {},
        ),
    ]
