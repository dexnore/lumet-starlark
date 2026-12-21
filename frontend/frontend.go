package frontend

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/dexnore/lumet-starlark/errtrace"
	"github.com/dexnore/lumet-starlark/starlarkrt"
	"github.com/dexnore/lumet-starlark/version"
	"github.com/dexnore/lumet/builder"
	"github.com/dexnore/lumet/frontend"
	"github.com/dexnore/lumet/gateway"
	targetpkg "github.com/dexnore/lumet/instructions"
	"github.com/dexnore/lumet/solver"
	"github.com/moby/buildkit/client/llb"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/solver/pb"
	"go.starlark.net/starlark"
)

// ReadFileFunc reads a file relative to the frontend's source context.
type ReadFileFunc func(ctx context.Context, filename string) ([]byte, error)

// EvalFunc executes a Starlark entrypoint file and returns its globals.
type EvalFunc func(ctx context.Context, filename string, data []byte, readFile ReadFileFunc) (*starlark.Thread, starlark.StringDict, error)

func cleanSnapshotPath(name string) (string, error) {
	cleaned := strings.TrimPrefix(path.Clean("/"+name), "/")
	if cleaned == "" || cleaned == "." {
		return "", fmt.Errorf("invalid filename %q", name)
	}
	return cleaned, nil
}

// BuildFunc returns a BuildKit gwclient.BuildFunc wired through lumet's
// builder, gateway, solver, and lumet-starlark's errtrace error wrapper.
func BuildFunc(eval EvalFunc) gwclient.BuildFunc {
	return builder.NewBuildFunc(func(ctx context.Context, c frontend.Client) (*gwclient.Result, error) {
		opts := c.BuildOpts().Opts
		rawFilename := opts["filename"]
		if rawFilename == "" {
			rawFilename = "main.py"
		}
		filename, err := cleanSnapshotPath(rawFilename)
		if err != nil {
			return nil, err
		}

		st := llb.Local("dockerfile",
			llb.SharedKeyHint("dockerfile"),
			llb.SessionID(c.BuildOpts().SessionID),
			llb.WithCustomName("[internal] load starlark definition from dockerfile"),
		)
		def, err := st.Marshal(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal local dockerfile context: %w", err)
		}
		defRes, err := c.Solve(ctx, gwclient.SolveRequest{
			Definition: def.ToPB(),
		})
		if err != nil {
			return nil, fmt.Errorf("failed to resolve local dockerfile context: %w", err)
		}
		ref, err := defRes.SingleRef()
		if err != nil {
			return nil, err
		}

		readFile := func(ctx context.Context, name string) ([]byte, error) {
			cleanName, err := cleanSnapshotPath(name)
			if err != nil {
				return nil, err
			}
			data, err := ref.ReadFile(ctx, gwclient.ReadRequest{
				Filename: cleanName,
			})
			if err != nil {
				return nil, fmt.Errorf("failed to read %q from local dockerfile context: %w", cleanName, err)
			}
			return data, nil
		}

		data, err := readFile(ctx, filename)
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
				return runMain(ctx, c, src, filename, data, readFile, eval)
			},
		})
		return res, err
	})
}

func runMain(ctx context.Context, c frontend.Client, src *Source, filename string, data []byte, readFile ReadFileFunc, eval EvalFunc) (*gwclient.Result, error) {
	ctx = starlarkrt.ContextWithGatewayClient(ctx, c)
	thread, globals, err := eval(ctx, filename, data, readFile)
	if err != nil {
		return nil, wrapEvalError(err, src.Sources(), thread)
	}

	fn, ok := globals["main"]
	if !ok {
		return nil, errtrace.WrapSource(fmt.Errorf("%s: missing main() entrypoint", src.Sources().Filename), src.Sources(), nil)
	}

	var callArgs starlark.Tuple
	if f, ok := fn.(*starlark.Function); ok && f.NumParams() > 0 {
		callArgs = starlark.Tuple{starlarkrt.FromGo(c)}
	}
	res, err := starlark.Call(thread, fn, callArgs, nil)
	if err != nil {
		return nil, wrapEvalError(fmt.Errorf("%s: main: %w", src.Sources().Filename, err), src.Sources(), thread)
	}

	if gv, ok := res.(interface{ GoValue() any }); ok {
		switch v := gv.GoValue().(type) {
		case *gwclient.Result:
			if v != nil {
				return v, nil
			}
		case *targetpkg.State:
			if v != nil {
				return solveLLB(ctx, c, v.Finalize().LLB)
			}
		case []targetpkg.Instruction:
			if len(v) > 0 {
				state, err := targetpkg.BuildStage(ctx, v, targetpkg.WithGatewayClient(c))
				if err != nil {
					return nil, err
				}
				return solveLLB(ctx, c, state.Finalize().LLB)
			}
		case llb.State:
			return solveLLB(ctx, c, v)
		}
	}

	if instrs, err := starlarkrt.UnpackAs[[]targetpkg.Instruction](thread, res); err == nil && len(instrs) > 0 {
		state, err := targetpkg.BuildStage(ctx, instrs, targetpkg.WithGatewayClient(c))
		if err != nil {
			return nil, err
		}
		return solveLLB(ctx, c, state.Finalize().LLB)
	}

	return nil, fmt.Errorf("%s: main() must return *client.Result, *instructions.State, []instructions.Instruction, or llb.State", src.Sources().Filename)
}

func solveLLB(ctx context.Context, c frontend.Client, st llb.State) (*gwclient.Result, error) {
	def, err := st.Marshal(ctx)
	if err != nil {
		return nil, err
	}
	return c.Solve(ctx, gwclient.SolveRequest{
		Definition: def.ToPB(),
		Evaluate:   true,
	})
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
