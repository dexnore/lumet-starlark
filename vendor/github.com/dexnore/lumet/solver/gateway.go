package solver

import (
	"context"
	"maps"

	"github.com/dexnore/lumet/gateway"
	"github.com/moby/buildkit/frontend/gateway/client"
	gwpb "github.com/moby/buildkit/frontend/gateway/pb"
	"github.com/moby/buildkit/solver/pb"
	"github.com/pkg/errors"
)

// ForwardGateway forwards the current build request to an external frontend
// image referenced by ref using BuildKit's gateway.v0 frontend.
func ForwardGateway(ctx context.Context, c client.Client, ref string) (*client.Result, error) {
	opts := make(map[string]string)
	maps.Copy(opts, c.BuildOpts().Opts)
	opts["source"] = ref
	opts[gateway.KeyCmdline] = ref

	gwcaps := c.BuildOpts().Caps
	var frontendInputs map[string]*pb.Definition
	if (&gwcaps).Supports(gwpb.CapFrontendInputs) == nil {
		inputs, err := c.Inputs(ctx)
		if err != nil {
			return nil, errors.Wrapf(err, "failed to get frontend inputs")
		}

		frontendInputs = make(map[string]*pb.Definition, len(inputs))
		for name, state := range inputs {
			def, err := state.Marshal(ctx)
			if err != nil {
				return nil, err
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
