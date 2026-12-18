"""Minimal runtime stage for the Go microservice."""

load("config.star", "BINARY_PATH", "DEFAULT_LABELS", "RUNTIME_IMAGE", "SERVICE_PORT")

def runtime_instructions(instructions):
    """Returns instructions for the final runtime container image."""
    return [
        instructions.from_(RUNTIME_IMAGE),
        instructions.label_map(DEFAULT_LABELS),
        instructions.run(["adduser", "-D", "-H", "-s", "/sbin/nologin", "appuser"], {}),
        instructions.copy([BINARY_PATH], "/usr/local/bin/server"),
        instructions.user("appuser"),
        instructions.expose([SERVICE_PORT]),
        instructions.healthcheck(
            ["wget", "-qO-", "http://127.0.0.1:8080/healthz"],
            {},
        ),
        instructions.entrypoint(["/usr/local/bin/server"]),
        instructions.cmd(["--addr", ":8080"]),
    ]
