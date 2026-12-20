package starlarkrt

import (
	"testing"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

func TestAttachSubmoduleCallableAndAttributes(t *testing.T) {
	var capturedLine int32
	sub := &starlarkstruct.Module{
		Name: "run",
		Members: starlark.StringDict{
			"exec": starlark.NewBuiltin("exec", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
				return starlark.String("exec-ok"), nil
			}),
		},
	}
	fn := starlark.NewBuiltin("run", func(thread *starlark.Thread, _ *starlark.Builtin, _ starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
		if pos, ok := CallerPosition(thread); ok {
			capturedLine = pos.Line
		}
		return starlark.String("call-ok"), nil
	})
	parent := &starlarkstruct.Module{
		Name: "instructions",
		Members: starlark.StringDict{
			"run": fn,
		},
	}
	AttachSubmodule(parent.Members, "run", sub)

	plain := &starlarkstruct.Module{
		Name:    "subrequests",
		Members: starlark.StringDict{"outline": starlark.String("outline-ok")},
	}
	AttachSubmodule(parent.Members, "subrequests", plain)

	globals, err := starlark.ExecFile(
		&starlark.Thread{Name: "test"},
		"build.star",
		"a = instructions.run()\nb = instructions.run.exec()\nc = instructions.subrequests.outline\n",
		starlark.StringDict{"instructions": parent},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := globals["a"]; got != starlark.String("call-ok") {
		t.Fatalf("instructions.run() = %v, want call-ok", got)
	}
	if got := globals["b"]; got != starlark.String("exec-ok") {
		t.Fatalf("instructions.run.exec() = %v, want exec-ok", got)
	}
	if got := globals["c"]; got != starlark.String("outline-ok") {
		t.Fatalf("instructions.subrequests.outline = %v, want outline-ok", got)
	}
	if capturedLine != 1 {
		t.Fatalf("captured caller line = %d, want 1", capturedLine)
	}
}
