package frontend

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ep0ll/lumet-starlark/errtrace"
	"github.com/ep0ll/lumet-starlark/starlarkrt"
	"github.com/ep0ll/lumet-starlark/version"
	"github.com/ep0ll/lumet/builder"
	"github.com/ep0ll/lumet/frontend"
	"github.com/ep0ll/lumet/gateway"
	targetpkg "github.com/ep0ll/lumet/instructions"
	"github.com/ep0ll/lumet/solver"
	"github.com/moby/buildkit/client/llb"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/solver/pb"
	"go.starlark.net/starlark"
)

// EvalFunc executes a Starlark entrypoint file and returns its globals.
type EvalFunc func(ctx context.Context, filename string, data []byte) (*starlark.Thread, starlark.StringDict, error)

// BuildFunc returns a BuildKit gwclient.BuildFunc wired through lumet's
// builder, gateway, solver, and lumet-starlark's errtrace error wrapper.
func BuildFunc(eval EvalFunc) gwclient.BuildFunc {
	return builder.NewBuildFunc(func(ctx context.Context, c frontend.Client) (*gwclient.Result, error) {
		opts := c.BuildOpts().Opts
		filename := opts["filename"]
		if filename == "" {
			filename = "main.py"
		}

		absFile, err := filepath.Abs(filename)
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(absFile)
		if err != nil {
			return nil, err
		}

		src := NewSource(c, filename, data)
		resolveMode := opts["image-resolve-mode"]

		wrapErr := func(err error, sm *llb.SourceMap, ranges []*pb.Range) error {
			return errtrace.WrapSource(err, sm, ranges)
		}

		gw := gateway.New(c,
			gateway.WithFrontendDetector(gateway.NewSyntaxDetector(
				"",
				ParseSyntax,
				gateway.IsExternalByAnnotation(RevisionAnnotationKey, version.Revision, resolveMode),
			)),
			gateway.WithErrorWrapper(wrapErr),
		)

		res, _, err := gw.HandleRequest(ctx, src, gateway.RequestHandler{
			ExternalFrontend: func(ctx context.Context, ref string) (*gwclient.Result, error) {
				return solver.ForwardGateway(ctx, c, ref)
			},
			Build: func(ctx context.Context) (*gwclient.Result, error) {
				return runMain(ctx, c, src, absFile, data, eval)
			},
		})
		return res, err
	})
}

func runMain(ctx context.Context, c frontend.Client, src *Source, absFile string, data []byte, eval EvalFunc) (*gwclient.Result, error) {
	thread, globals, err := eval(ctx, absFile, data)
	if err != nil {
		return nil, wrapEvalError(err, src.Sources(), thread)
	}

	fn, ok := globals["main"]
	if !ok {
		return nil, errtrace.WrapSource(fmt.Errorf("%s: missing main() entrypoint", src.Sources().Filename), src.Sources(), nil)
	}

	res, err := starlark.Call(thread, fn, starlark.Tuple{starlarkrt.FromGo(c)}, nil)
	if err != nil {
		return nil, wrapEvalError(fmt.Errorf("%s: main: %w", src.Sources().Filename, err), src.Sources(), thread)
	}

	if r, err := starlarkrt.UnpackAs[*gwclient.Result](thread, res); err == nil && r != nil {
		return r, nil
	}

	if state, err := starlarkrt.UnpackAs[*targetpkg.State](thread, res); err == nil && state != nil {
		def, err := state.LLB.Marshal(ctx)
		if err != nil {
			return nil, err
		}
		return c.Solve(ctx, gwclient.SolveRequest{
			Definition: def.ToPB(),
		})
	}

	return nil, fmt.Errorf("%s: main() must return *client.Result or *instructions.State", src.Sources().Filename)
}

func wrapEvalError(err error, sm *llb.SourceMap, thread *starlark.Thread) error {
	var opts []errtrace.Option
	if thread != nil {
		if cs := thread.CallStack(); len(cs) > 0 {
			opts = append(opts, errtrace.WithCallStack(cs))
		}
	}
	return errtrace.WrapSource(err, sm, nil, opts...)
}
