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
	llbgen "github.com/ep0ll/lumet-starlark/starlark/gen/llb"
	imagemetaresolvergen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/imagemetaresolver"
	llbbuildgen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/llbbuild"
	sourceresolvergen "github.com/ep0ll/lumet-starlark/starlark/gen/llb/sourceresolver"
	"github.com/ep0ll/lumet-starlark/starlarkrt"
	"go.starlark.net/starlark"
)

func testPredeclared() starlark.StringDict {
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

func TestReleaseExampleCarriesStagesStarLine53SourceMap(t *testing.T) {
	absMain, err := filepath.Abs("main.py")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(absMain)
	if err != nil {
		t.Fatal(err)
	}

	thread := &starlark.Thread{
		Name: absMain,
		Load: newTestLoader(filepath.Dir(absMain)),
	}
	globals, err := starlark.ExecFile(thread, absMain, data, testPredeclared())
	if err != nil {
		t.Fatal(err)
	}

	res, err := starlark.Call(thread, globals["main"], nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	instrs, err := starlarkrt.UnpackAs[[]targetpkg.Instruction](thread, res)
	if err != nil {
		t.Fatal(err)
	}

	state, err := targetpkg.BuildStage(context.Background(), instrs)
	if err != nil {
		t.Fatal(err)
	}

	def, err := state.Finalize().LLB.Marshal(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if def.Source == nil || len(def.Source.Locations) == 0 {
		t.Fatalf("expected source locations in LLB definition, got %#v", def.Source)
	}

	foundLine64 := false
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
				if r.Start != nil && r.Start.Line == 64 {
					foundLine64 = true
				}
			}
		}
	}

	if !foundLine64 {
		t.Fatalf("expected source location in stages.star line 64, got infos=%+v locations=%+v", def.Source.Infos, def.Source.Locations)
	}
}

func TestBuildStageCarriesStagesStarLine53SourceMap(t *testing.T) {
	absMain, err := filepath.Abs("main.py")
	if err != nil {
		t.Fatal(err)
	}

	thread := &starlark.Thread{
		Name: absMain,
		Load: newTestLoader(filepath.Dir(absMain)),
	}
	globals, err := starlark.ExecFile(
		thread,
		absMain,
		`load("stages.star", "base_instructions", "build_instructions", "release_instructions", "version_instructions", "xx_instructions")
xx = xx_instructions(instructions)
base = base_instructions(instructions, xx)
version = version_instructions(instructions, base)
build = build_instructions(instructions, base, version)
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

	def, err := state.Finalize().LLB.Marshal(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if def.Source == nil || len(def.Source.Locations) == 0 {
		t.Fatalf("expected source locations in LLB definition, got %#v", def.Source)
	}

	foundLine53 := false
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
				if r.Start != nil && r.Start.Line == 53 {
					foundLine53 = true
				}
			}
		}
	}

	if !foundLine53 {
		t.Fatalf("expected source location in stages.star line 53, got infos=%+v locations=%+v", def.Source.Infos, def.Source.Locations)
	}
}
