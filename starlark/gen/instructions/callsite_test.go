package instructions

import (
	"context"
	"testing"

	targetpkg "github.com/dexnore/lumet/instructions"
	llbgen "github.com/dexnore/lumet-starlark/starlark/gen/llb"
	"github.com/dexnore/lumet-starlark/starlarkrt"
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

func TestStarlarkInstructionSourceLocationCanBeOverridden(t *testing.T) {
	globals := make(starlark.StringDict, len(Module.Members)+1)
	for name, value := range Module.Members {
		globals[name] = value
	}
	globals["new_source_map"] = llbgen.Module.Members["new_source_map"]

	result, err := starlark.ExecFile(
		&starlark.Thread{Name: "source-location-override-test"},
		"build.star",
		`sm = new_source_map(None, "override.star", "starlark", b"")
instr = with_location(
    workdir("/app"),
    sm,
    {"start": {"line": 77, "character": 2}, "end": {"line": 77, "character": 8}},
)
`,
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
	if def.Source == nil {
		t.Fatal("expected an overridden source location in the LLB definition")
	}

	foundOverride := false
	for _, locations := range def.Source.Locations {
		for _, location := range locations.Locations {
			if location.SourceIndex < 0 || int(location.SourceIndex) >= len(def.Source.Infos) {
				continue
			}
			source := def.Source.Infos[location.SourceIndex]
			for _, sourceRange := range location.Ranges {
				if source.Filename == "override.star" && sourceRange.Start != nil && sourceRange.Start.Line == 77 {
					foundOverride = true
				}
			}
		}
	}
	if !foundOverride {
		t.Fatalf("expected override.star line 77, got source infos %+v and locations %+v", def.Source.Infos, def.Source.Locations)
	}
	for _, source := range def.Source.Infos {
		if source.Filename == "build.star" {
			t.Fatalf("automatic build.star location was not replaced: %#v", def.Source.Infos)
		}
	}
}

func TestStarlarkWithConstraintsCanOverrideSourceLocation(t *testing.T) {
	globals := make(starlark.StringDict, len(Module.Members)+1)
	for name, value := range Module.Members {
		globals[name] = value
	}
	globals["new_source_map"] = llbgen.Module.Members["new_source_map"]

	result, err := starlark.ExecFile(
		&starlark.Thread{Name: "source-location-constraints-test"},
		"build.star",
		`sm = new_source_map(None, "constraints-override.star", "starlark", b"")
location = sm.location([
    {"start": {"line": 88, "character": 3}, "end": {"line": 88, "character": 9}},
])
instr = with_constraints(workdir("/app"), location)
`,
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
	if def.Source == nil {
		t.Fatal("expected a constraints-provided source location in the LLB definition")
	}

	foundOverride := false
	for _, locations := range def.Source.Locations {
		for _, location := range locations.Locations {
			if location.SourceIndex < 0 || int(location.SourceIndex) >= len(def.Source.Infos) {
				continue
			}
			source := def.Source.Infos[location.SourceIndex]
			for _, sourceRange := range location.Ranges {
				if source.Filename == "constraints-override.star" && sourceRange.Start != nil && sourceRange.Start.Line == 88 {
					foundOverride = true
				}
			}
		}
	}
	if !foundOverride {
		t.Fatalf("expected constraints-override.star line 88, got source infos %#v and locations %#v", def.Source.Infos, def.Source.Locations)
	}
	for _, source := range def.Source.Infos {
		if source.Filename == "build.star" {
			t.Fatalf("automatic build.star location was not replaced: %#v", def.Source.Infos)
		}
	}
}

func TestStarlarkSubmodulesUnderInstructions(t *testing.T) {
	result, err := starlark.ExecFile(
		&starlark.Thread{Name: "submodules-test"},
		"build.star",
		`instr = instructions.run(instructions.run.exec("echo", "ok"))
_copy_instr = instructions.copy(instructions.copy.src("."), instructions.copy.dest("/app"))
_add_instr = instructions.add(instructions.add.src("."), instructions.add.dest("/app"))
_from_instr = instructions.from_("alpine:3.20")
_reset_key = instructions.from_.reset_cmd
_hc_instr = instructions.healthcheck(test=instructions.healthcheck.cmd("true"))
_outline = instructions.subrequests.outline
`,
		starlark.StringDict{"instructions": Module},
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
				if sourceRange.Start != nil && sourceRange.Start.Line == 1 {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatalf("expected source location on build.star line 1, got %#v", def.Source.Locations)
	}
}
