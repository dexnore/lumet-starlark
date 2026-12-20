"""Entrypoint for the direct LLB multi-step pipeline example.

Expects predeclared modules: lumet, buildkit.
"""

load("pipeline.star", "build_artifacts", "run_checks")
load("sources.star", "create_sources")

llb = buildkit.client.llb

def main():
    """Constructs the LLB graph and optionally solves it with gateway client."""
    sources = create_sources(llb)
    checks = run_checks(llb, sources.base, sources.src)
    artifacts = build_artifacts(llb, sources.base, sources.src)

    merged = llb.merge(checks + [artifacts])
    c = lumet.client()
    if c == None:
        return merged

    defn = merged.marshal()
    return c.solve({
        "definition": defn.to_pb(),
    })
