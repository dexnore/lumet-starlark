package lumet_starlark_release_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	targetpkg "github.com/ep0ll/lumet/instructions"
	contextgen "github.com/ep0ll/lumet-starlark/starlark/gen/context"
	gatewayclientgen "github.com/ep0ll/lumet-starlark/starlark/gen/gateway/client"
	instructionsgen "github.com/ep0ll/lumet-starlark/starlark/gen/instructions"
	addgen "github.com/ep0ll/lumet-starlark/starlark/gen/instructions/add"
	copygen "github.com/ep0ll/lumet-starlark/starlark/gen/instructions/copy"
	fromgen "github.com/ep0ll/lumet-starlark/starlark/gen/instructions/from"
	healthcheckgen "github.com/ep0ll/lumet-starlark/starlark/gen/instructions/healthcheck"
	rungen "github.com/ep0ll/lumet-starlark/starlark/gen/instructions/run"
	subrequestsgen "github.com/ep0ll/lumet-starlark/starlark/gen/instructions/subrequests"
	llbgen "github.com/ep0ll/lumet-starlark/starlark/gen/llb"
	imagemetaresolvergen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/imagemetaresolver"
	llbbuildgen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/llbbuild"
	sourceresolvergen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/sourceresolver"
	"github.com/ep0ll/lumet-starlark/starlarkrt"
	"github.com/moby/buildkit/client/llb"
	"go.starlark.net/starlark"
)

func testPredeclared() starlark.StringDict {
	return starlark.StringDict{
		"llb":               llbgen.Module,
		"llbbuild":          llbbuildgen.Module,
		"sourceresolver":    sourceresolvergen.Module,
		"imagemetaresolver": imagemetaresolvergen.Module,
		"instructions":      instructionsgen.Module,
		"add":               addgen.Module,
		"copy":              copygen.Module,
		"from_":             fromgen.Module,
		"healthcheck":       healthcheckgen.Module,
		"run":               rungen.Module,
		"subrequests":       subrequestsgen.Module,
		"context":           contextgen.Module,
		"client":            gatewayclientgen.Module,
	}
}

func newTestLoader(baseDir string) func(thread *starlark.Thread, module string) (starlark.StringDict, error) {
	cache := map[string]starlark.StringDict{}
	return func(thread *starlark.Thread, module string) (starlark.StringDict, error) {
		path := filepath.Clean(filepath.Join(baseDir, module))
		if cached, ok := cache[path]; ok {
			return cached, nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		subThread := &starlark.Thread{
			Name: path,
			Load: newTestLoader(filepath.Dir(path)),
		}
		globals, err := starlark.ExecFile(subThread, path, data, testPredeclared())
		if err != nil {
			return nil, err
		}
		cache[path] = globals
		return globals, nil
	}
}

func newTestThread(t *testing.T) (string, *starlark.Thread) {
	t.Helper()
	absMain, err := filepath.Abs("main.py")
	if err != nil {
		t.Fatal(err)
	}
	return absMain, &starlark.Thread{
		Name: absMain,
		Load: newTestLoader(filepath.Dir(absMain)),
	}
}

func marshalFinalized(t *testing.T, state *targetpkg.State) *llb.Definition {
	t.Helper()
	def, err := state.Finalize().LLB.Marshal(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return def
}

func TestReleaseExampleCarriesStagesStarLine53SourceMap(t *testing.T) {
	absMain, thread := newTestThread(t)
	data, err := os.ReadFile(absMain)
	if err != nil {
		t.Fatal(err)
	}
	globals, err := starlark.ExecFile(thread, absMain, data, testPredeclared())
	if err != nil {
		t.Fatal(err)
	}

	res, err := starlark.Call(thread, globals["main"], nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	state, err := starlarkrt.UnpackAs[*targetpkg.State](thread, res)
	if err != nil {
		t.Fatal(err)
	}

	def := marshalFinalized(t, state)
	assertHasStagesStarLine(t, def, 42)
}

func TestBuildStageCarriesStagesStarLine53SourceMap(t *testing.T) {
	absMain, thread := newTestThread(t)
	globals, err := starlark.ExecFile(
		thread,
		absMain,
		`load("stages.star", "base_instructions", "build_instructions", "release_instructions", "version_instructions", "xx_instructions")
xx = instructions.build_stage(xx_instructions(instructions))
base = instructions.build_stage(base_instructions(instructions, xx))
version = instructions.build_stage(version_instructions(instructions, base))
build = instructions.build_stage(build_instructions(instructions, base, version))
stage = instructions.build_stage(release_instructions(instructions, build))
`,
		testPredeclared(),
	)
	if err != nil {
		t.Fatal(err)
	}

	state, err := starlarkrt.UnpackAs[*targetpkg.State](nil, globals["stage"])
	if err != nil {
		t.Fatal(err)
	}

	def := marshalFinalized(t, state)
	assertHasStagesStarLine(t, def, 42)
}

func assertHasStagesStarLine(t *testing.T, def *llb.Definition, wantLine int32) {
	t.Helper()
	if def.Source == nil || len(def.Source.Locations) == 0 {
		t.Fatalf("expected source locations in LLB definition, got %#v", def.Source)
	}
	for _, locations := range def.Source.Locations {
		for _, loc := range locations.Locations {
			if loc.SourceIndex < 0 || int(loc.SourceIndex) >= len(def.Source.Infos) {
				continue
			}
			info := def.Source.Infos[loc.SourceIndex]
			if !strings.HasSuffix(info.Filename, "stages.star") {
				continue
			}
			for _, r := range loc.Ranges {
				if r.Start != nil && r.Start.Line == wantLine {
					return
				}
			}
		}
	}
	t.Fatalf("expected source location in stages.star line %d, got infos=%+v locations=%+v", wantLine, def.Source.Infos, def.Source.Locations)
}
