package builder

import (
	"context"

	"github.com/dexnore/lumet/frontend"
	"github.com/dexnore/lumet/solver"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/pkg/errors"
)

// Handler handles a BuildKit gateway request with a wrapped frontend.Client.
// Callers have full control over gateway creation, external frontend detection,
// subrequests, error wrapping, and solving.
type Handler func(ctx context.Context, client frontend.Client) (*gwclient.Result, error)

// FrontendFactory constructs a solver.Frontend and optional solver.Option values
// for an incoming build request.
type FrontendFactory func(ctx context.Context, client frontend.Client) (solver.Frontend, []solver.Option, error)

// Build initializes a frontend.Client, enables panic recovery when the "debug"
// build opt is set, and invokes handler.
func Build(ctx context.Context, c gwclient.Client, handler Handler) (_ *gwclient.Result, err error) {
	if handler == nil {
		return nil, errors.New("builder: nil handler")
	}

	clnt, err := frontend.NewClient(c)
	if err != nil {
		return nil, err
	}

	var debug bool
	defer func() {
		if debug {
			RecoverFromPanic(&err)
		}
	}()

	_, debug = clnt.BuildOpts().Opts["debug"]

	return handler(ctx, clnt)
}

// NewBuildFunc returns a gwclient.BuildFunc suitable for passing directly to
// grpcclient.RunFromEnvironment with complete control over request handling.
func NewBuildFunc(handler Handler) gwclient.BuildFunc {
	return func(ctx context.Context, c gwclient.Client) (*gwclient.Result, error) {
		return Build(ctx, c, handler)
	}
}

// NewSolverBuildFunc returns a gwclient.BuildFunc that builds a solver.Solver
// using factory and invokes Solve.
func NewSolverBuildFunc(factory FrontendFactory) gwclient.BuildFunc {
	return NewBuildFunc(func(ctx context.Context, client frontend.Client) (*gwclient.Result, error) {
		if factory == nil {
			return nil, errors.New("builder: nil frontend factory")
		}
		fe, opts, err := factory(ctx, client)
		if err != nil {
			return nil, err
		}
		return solver.New(client, fe, opts...).Solve(ctx)
	})
}
