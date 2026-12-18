"""LLB source states and source maps for the multi-platform pipeline."""

def create_sources(llb, image_ref = "golang:1.23-alpine", context_name = "context"):
    """Creates base image and local context states with a Starlark source map."""
    sm = llb.new_source_map(None, "sources.star", "starlark", b"")
    base = llb.image(image_ref)
    src = llb.local(context_name)
    return struct(base = base, src = src, source_map = sm)
