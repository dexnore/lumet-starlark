package instructions

import (
	"context"
	"testing"

	targetpkg "github.com/ep0ll/lumet/instructions"
	"github.com/ep0ll/lumet-starlark/starlarkrt"
	"go.starlark.net/starlark"
)

func TestStarlarkInstructionCarriesCallerSourceLocation(t *testing.T) {
	globals := make(starlark.StringDict, len(Module.Members))
	for name, value := range Module.Members {
		globals[name] = value
	}

	result, err := starlark.ExecFile(
		&starlark.Thread{Name: "source-location-test"},
		"build.star",
		"# a comment\ninstr = workdir(\"/app\")\n",
		globals,
	)
	if err != nil {
		t.Fatal(err)
	}

	instr, err := starlarkrt.UnpackAs[targetpkg.Instruction](nil, result["instr"])
	if err != nil {
		t.Fatal(err)
	}
	state, err := targetpkg.BuildStage(context.Background(), []targetpkg.Instruction{instr})
	if err != nil {
		t.Fatal(err)
	}
	def, err := state.LLB.Marshal(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if def.Source == nil || len(def.Source.Locations) == 0 {
		t.Fatalf("expected Starlark caller locations in LLB definition, got %#v", def.Source)
	}

	found := false
	for _, locations := range def.Source.Locations {
		for _, location := range locations.Locations {
			for _, sourceRange := range location.Ranges {
				if sourceRange.Start != nil && sourceRange.Start.Line == 2 {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatalf("expected a source range on build.star line 2, got %#v", def.Source.Locations)
	}
}
