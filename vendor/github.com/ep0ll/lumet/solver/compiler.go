package solver

import (
	"context"

	"github.com/ep0ll/lumet/sbom"
	"github.com/moby/buildkit/client/llb"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	dockerspec "github.com/moby/docker-image-spec/specs-go/v1"
	ocispecs "github.com/opencontainers/image-spec/specs-go/v1"
)

// Compiled is the frontend-agnostic output of compiling one platform variant.
// Any producer (Dexfile text parser, lumet instructions, hand-written LLB)
// only has to fill this in; the solver never looks at how it was produced.
type Compiled struct {
	State     llb.State
	Image     *dockerspec.DockerOCIImage
	BaseImage *dockerspec.DockerOCIImage
	// SBOM may be nil when SBOM scanning is not configured.
	SBOM *sbom.SBOMTargets
}

// Compiler turns a build definition into LLB for a single target platform.
// platform is nil when the request did not specify any platforms; idx is the
// platform index (0 is the primary one, which should be the only one that
// emits lint/warnings).
type Compiler interface {
	Compile(ctx context.Context, platform *ocispecs.Platform, idx int) (*Compiled, error)
}

// CompilerFunc adapts a function to Compiler.
type CompilerFunc func(ctx context.Context, platform *ocispecs.Platform, idx int) (*Compiled, error)

func (f CompilerFunc) Compile(ctx context.Context, p *ocispecs.Platform, idx int) (*Compiled, error) {
	return f(ctx, p, idx)
}

// Frontend handles one complete gateway request: a normal build and/or
// subrequests (outline, targets, lint, ...).
type Frontend interface {
	Handle(ctx context.Context) (*gwclient.Result, error)
}

// FrontendFactory creates the Frontend for a Solver. It is called once per
// Solve, so it can read request options from s.Client().
type FrontendFactory func(ctx context.Context, s *Solver) (Frontend, error)
