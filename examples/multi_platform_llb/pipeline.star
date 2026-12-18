"""Parallel LLB pipeline stages for lint, test, and build."""

def run_checks(llb, base, src):
    """Runs lint and unit tests against the mounted source tree."""
    work = base.dir("/src")
    lint = work.run(llb.args(["go", "vet", "./..."]))
    lint.add_mount("/src", src)

    test = work.run(llb.args(["go", "test", "./..."]))
    test.add_mount("/src", src)

    return [lint.root(), test.root()]

def build_artifacts(llb, base, src):
    """Builds the application binary into /out/app."""
    work = base.dir("/src")
    exec_state = work.run(llb.args(["go", "build", "-o", "/out/app", "."]))
    exec_state.add_mount("/src", src)
    return exec_state.add_mount("/out", llb.scratch())
