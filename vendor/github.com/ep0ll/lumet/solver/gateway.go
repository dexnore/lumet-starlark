package solver

import (
	"context"
	"maps"

	"github.com/moby/buildkit/frontend/gateway/client"
	gwpb "github.com/moby/buildkit/frontend/gateway/pb"
	"github.com/moby/buildkit/solver/pb"
	"github.com/pkg/errors"
)

// ForwardGateway re-dispatches the build to an external frontend image (ref),
// e.g. for "# syntax=" style directives.
//
// "cmdline" mirrors "source" because BuildKit's dockerfile frontend reads the
// frontend image reference from that key.
func ForwardGateway(ctx context.Context, c client.Client, ref string) (*client.Result, error) {
	bo := c.BuildOpts()

	// Clone: bo.Opts is shared with the caller and other solvers; writing
	// "source"/"cmdline" into it used to leak into later nested builds.
	opts := maps.Clone(bo.Opts)
	if opts == nil {
		opts = map[string]string{}
	}
	opts["source"] = ref
	opts["cmdline"] = ref

	var frontendInputs map[string]*pb.Definition
	caps := bo.Caps
	if (&caps).Supports(gwpb.CapFrontendInputs) == nil {
		inputs, err := c.Inputs(ctx)
		if err != nil {
			return nil, errors.Wrap(err, "failed to get frontend inputs")
		}
		frontendInputs = make(map[string]*pb.Definition, len(inputs))
		for name, state := range inputs {
			def, err := state.Marshal(ctx)
			if err != nil {
				return nil, errors.Wrapf(err, "failed to marshal frontend input %q", name)
			}
			frontendInputs[name] = def.ToPB()
		}
	}

	return c.Solve(ctx, client.SolveRequest{
		Frontend:       "gateway.v0",
		FrontendOpt:    opts,
		FrontendInputs: frontendInputs,
	})
}
