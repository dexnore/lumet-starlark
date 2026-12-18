package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	targetpkg "github.com/ep0ll/lumet/instructions"
	contextgen "github.com/ep0ll/lumet-starlark/starlark/gen/context"
	gatewayclientgen "github.com/ep0ll/lumet-starlark/starlark/gen/gateway/client"
	instructionsgen "github.com/ep0ll/lumet-starlark/starlark/gen/instructions"
	llbgen "github.com/ep0ll/lumet-starlark/starlark/gen/llb"
	imagemetaresolvergen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/imagemetaresolver"
	llbbuildgen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/llbbuild"
	sourceresolvergen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/sourceresolver"
	"github.com/ep0ll/lumet-starlark/starlarkrt"
	"github.com/ep0ll/lumet-starlark/version"
	"github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/frontend/gateway/grpcclient"
	"go.starlark.net/starlark"
)

func predeclared() starlark.StringDict {
	return starlark.StringDict{
		"llb":               llbgen.Module,
		"llbbuild":          llbbuildgen.Module,
		"sourceresolver":    sourceresolvergen.Module,
		"imagemetaresolver": imagemetaresolvergen.Module,
		"instructions":      instructionsgen.Module,
		"context":           contextgen.Module,
		"client":            gatewayclientgen.Module,
	}
}

func newLoader(baseDir string) func(thread *starlark.Thread, module string) (starlark.StringDict, error) {
	cache := map[string]starlark.StringDict{}
	return func(thread *starlark.Thread, module string) (starlark.StringDict, error) {
		path := module
		if !filepath.IsAbs(path) {
			path = filepath.Join(baseDir, module)
		}
		path = filepath.Clean(path)
		if cached, ok := cache[path]; ok {
			return cached, nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		subThread := &starlark.Thread{
			Name:  path,
			Load:  newLoader(filepath.Dir(path)),
			Print: thread.Print,
		}
		if ctx := starlarkrt.ContextFromThread(thread); ctx != nil {
			starlarkrt.ThreadWithContext(subThread, ctx)
		}
		globals, err := starlark.ExecFile(subThread, path, data, predeclared())
		if err != nil {
			return nil, err
		}
		cache[path] = globals
		return globals, nil
	}
}

func build(ctx context.Context, c client.Client) (*client.Result, error) {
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

	thread := &starlark.Thread{
		Name: absFile,
		Load: newLoader(filepath.Dir(absFile)),
		Print: func(_ *starlark.Thread, msg string) {
			fmt.Println(msg)
		},
	}
	starlarkrt.ThreadWithContext(thread, ctx)

	globals, err := starlark.ExecFile(thread, absFile, data, predeclared())
	if err != nil {
		return nil, err
	}

	fn, ok := globals["main"]
	if !ok {
		return nil, fmt.Errorf("%s: missing main() entrypoint", filename)
	}

	res, err := starlark.Call(thread, fn, starlark.Tuple{starlarkrt.FromGo(c)}, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: main: %w", filename, err)
	}

	if r, err := starlarkrt.UnpackAs[*client.Result](thread, res); err == nil && r != nil {
		return r, nil
	}

	if state, err := starlarkrt.UnpackAs[*targetpkg.State](thread, res); err == nil && state != nil {
		def, err := state.LLB.Marshal(ctx)
		if err != nil {
			return nil, err
		}
		return c.Solve(ctx, client.SolveRequest{
			Definition: def.ToPB(),
		})
	}

	return nil, fmt.Errorf("%s: main() must return *client.Result or *instructions.State", filename)
}

func main() {
	var file string
	var callMain bool
	var showVersion bool
	flag.StringVar(&file, "file", "", "path to Starlark entrypoint file (e.g. main.py)")
	flag.BoolVar(&callMain, "call-main", true, "invoke main() if defined in the entrypoint file")
	flag.BoolVar(&showVersion, "version", false, "print version information and exit")
	flag.Parse()

	if showVersion {
		fmt.Printf("%s %s %s\n", version.Package, version.Version, version.Revision)
		return
	}

	if file == "" && flag.NArg() > 0 {
		file = flag.Arg(0)
	}
	if file == "" {
		if err := grpcclient.RunFromEnvironment(context.Background(), build); err != nil {
			panic(err)
		}
		return
	}

	absFile, err := filepath.Abs(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lumet-starlark: %v\n", err)
		os.Exit(1)
	}
	data, err := os.ReadFile(absFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lumet-starlark: %v\n", err)
		os.Exit(1)
	}

	thread := &starlark.Thread{
		Name: absFile,
		Load: newLoader(filepath.Dir(absFile)),
		Print: func(_ *starlark.Thread, msg string) {
			fmt.Println(msg)
		},
	}

	globals, err := starlark.ExecFile(thread, absFile, data, predeclared())
	if err != nil {
		fmt.Fprintf(os.Stderr, "lumet-starlark: %v\n", err)
		os.Exit(1)
	}

	if callMain {
		if fn, ok := globals["main"]; ok {
			res, err := starlark.Call(thread, fn, nil, nil)
			if err != nil {
				fmt.Fprintf(os.Stderr, "lumet-starlark: main: %v\n", err)
				os.Exit(1)
			}
			if res != starlark.None {
				fmt.Println(res.String())
			}
		}
	}
}
