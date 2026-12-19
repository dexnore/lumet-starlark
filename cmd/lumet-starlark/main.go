package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ep0ll/lumet-starlark/frontend"
	contextgen "github.com/ep0ll/lumet-starlark/starlark/gen/context"
	gatewayclientgen "github.com/ep0ll/lumet-starlark/starlark/gen/gateway/client"
	instructionsgen "github.com/ep0ll/lumet-starlark/starlark/gen/instructions"
	llbgen "github.com/ep0ll/lumet-starlark/starlark/gen/llb"
	imagemetaresolvergen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/imagemetaresolver"
	llbbuildgen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/llbbuild"
	sourceresolvergen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/sourceresolver"
	"github.com/ep0ll/lumet-starlark/starlarkrt"
	"github.com/ep0ll/lumet-starlark/version"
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

func newLoader(baseDir string, readFile frontend.ReadFileFunc) func(thread *starlark.Thread, module string) (starlark.StringDict, error) {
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
		ctx := starlarkrt.ContextFromThread(thread)
		if ctx == nil {
			ctx = context.Background()
		}
		var (
			data []byte
			err  error
		)
		if readFile != nil {
			data, err = readFile(ctx, path)
		} else {
			data, err = os.ReadFile(path)
		}
		if err != nil {
			return nil, err
		}
		subThread := &starlark.Thread{
			Name:  path,
			Load:  newLoader(filepath.Dir(path), readFile),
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

func evalFile(ctx context.Context, filename string, data []byte, readFile frontend.ReadFileFunc) (*starlark.Thread, starlark.StringDict, error) {
	thread := &starlark.Thread{
		Name: filename,
		Load: newLoader(filepath.Dir(filename), readFile),
		Print: func(_ *starlark.Thread, msg string) {
			fmt.Println(msg)
		},
	}
	starlarkrt.ThreadWithContext(thread, ctx)

	globals, err := starlark.ExecFile(thread, filename, data, predeclared())
	if err != nil {
		return thread, nil, err
	}
	return thread, globals, nil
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
		if err := grpcclient.RunFromEnvironment(context.Background(), frontend.BuildFunc(evalFile)); err != nil {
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
		Load: newLoader(filepath.Dir(absFile), nil),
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
