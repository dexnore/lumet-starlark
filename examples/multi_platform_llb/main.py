"""Entrypoint for the direct LLB multi-step pipeline example.

Expects predeclared modules: llb, gateway.
"""

load("pipeline.star", "build_artifacts", "run_checks")
load("sources.star", "create_sources")

def main(c = None):
    """Constructs the LLB graph and optionally solves it with gateway client."""
    sources = create_sources(llb)
    checks = run_checks(llb, sources.base, sources.src)
    artifacts = build_artifacts(llb, sources.base, sources.src)

    merged = llb.merge(checks + [artifacts])
    if c == None:
        return merged

    defn = merged.marshal()
    return c.solve({
        "definition": defn.to_pb(),
    })
