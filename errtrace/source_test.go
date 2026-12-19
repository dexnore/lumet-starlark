package errtrace

import (
	"errors"
	"strings"
	"testing"

	"github.com/moby/buildkit/client/llb"
	"github.com/moby/buildkit/solver/errdefs"
	pb "github.com/moby/buildkit/solver/pb"
	"go.starlark.net/starlark"
)

func TestWithSourceNil(t *testing.T) {
	if got := WithSource(nil, &errdefs.Source{}); got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
	if got := WrapSource(nil, &llb.SourceMap{}, nil); got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
	base := errors.New("boom")
	if got := WrapSource(base, nil, nil); got != base {
		t.Fatalf("expected original error when SourceMap is nil, got %v", got)
	}
}

func TestPropagationTraceWithPBRangeAndCallStack(t *testing.T) {
	root := errors.New("invalid image reference")

	helperSM := &llb.SourceMap{
		Filename: "/app/helpers.star",
		Language: "starlark",
		Data:     []byte("def helper():\n    return llb.image(\"bad:ref\")\n"),
	}
	builderSM := &llb.SourceMap{
		Filename: "/app/builder.star",
		Language: "starlark",
		Data:     []byte("def build_app():\n    return helper()\n"),
	}
	mainSM := &llb.SourceMap{
		Filename: "/app/main.py",
		Language: "starlark",
		Data:     []byte("def main(c):\n    return build_app()\n"),
	}

	err := WrapSource(root, helperSM, []*pb.Range{{
		Start: &pb.Position{Line: 2, Character: 12},
		End:   &pb.Position{Line: 2, Character: 31},
	}}, WithMessage("helper"))
	err = WrapSource(err, builderSM, []*pb.Range{{
		Start: &pb.Position{Line: 2, Character: 12},
		End:   &pb.Position{Line: 2, Character: 20},
	}}, WithMessage("build_app"))
	err = WrapSource(err, mainSM, []*pb.Range{{
		Start: &pb.Position{Line: 2, Character: 12},
		End:   &pb.Position{Line: 2, Character: 23},
	}}, WithMessage("main"))

	if !errors.Is(err, root) {
		t.Fatalf("expected errors.Is(err, root) to be true")
	}

	sources := Sources(err)
	if len(sources) != 3 {
		t.Fatalf("expected 3 sources, got %d", len(sources))
	}
	if sources[0].Info.Filename != "/app/helpers.star" || sources[2].Info.Filename != "/app/main.py" {
		t.Fatalf("unexpected source order: %v, %v, %v", sources[0].Info.Filename, sources[1].Info.Filename, sources[2].Info.Filename)
	}

	cs := CallStack(err)
	if len(cs) != 3 {
		t.Fatalf("expected 3 CallFrames, got %d", len(cs))
	}
	// Outermost first to match starlark.CallStack convention.
	if cs[0].Name != "main" || cs[2].Name != "helper" {
		t.Fatalf("unexpected CallStack order: %+v", cs)
	}

	formatted := FormatTrace(err)
	for _, want := range []string{
		"error: invalid image reference",
		"propagation trace (origin -> caller):",
		"[origin] /app/helpers.star:2:12",
		`return llb.image("bad:ref")`,
		"[via] /app/builder.star:2:12",
		"[via] /app/main.py:2:12",
		"Traceback (most recent call last):",
		"/app/main.py:2:12: in main",
		"/app/helpers.star:2:12: in helper",
	} {
		if !strings.Contains(formatted, want) {
			t.Errorf("formatted trace missing %q:\n%s", want, formatted)
		}
	}
	if strings.Contains(formatted, ">>>") || strings.Contains(formatted, "--------------------") {
		t.Errorf("formatted trace should not use Dockerfile snippet box formatting:\n%s", formatted)
	}

	var se *SourceError
	if !errors.As(err, &se) {
		t.Fatalf("expected errors.As to match *SourceError")
	}
	if se.ToProto() == nil {
		t.Fatalf("expected ToProto() to return non-nil TypedErrorProto")
	}
}

func TestStarlarkEvalErrorCallStack(t *testing.T) {
	thread := &starlark.Thread{Name: "test"}
	_, evalErr := starlark.ExecFile(thread, "/app/fail.star", "def inner():\n    fail(\"boom\")\ndef outer():\n    inner()\nouter()\n", nil)
	if evalErr == nil {
		t.Fatal("expected Starlark evaluation error")
	}

	wrapped := WrapSource(evalErr, &llb.SourceMap{
		Filename: "/app/fail.star",
		Data:     []byte("def inner():\n    fail(\"boom\")\ndef outer():\n    inner()\nouter()\n"),
	}, []*pb.Range{{Start: &pb.Position{Line: 2, Character: 5}}})

	cs := CallStack(wrapped)
	if len(cs) < 2 {
		t.Fatalf("expected at least 2 CallFrames from EvalError, got %d: %v", len(cs), cs)
	}
	formatted := FormatTrace(wrapped)
	if !strings.Contains(formatted, "Traceback (most recent call last):") || !strings.Contains(formatted, "in inner") {
		t.Errorf("expected Starlark traceback in formatted output:\n%s", formatted)
	}
}

func TestInteropWithBuildKitSourceError(t *testing.T) {
	root := errors.New("exit code 1")
	bkErr := errdefs.WithSource(root, &errdefs.Source{
		Info: &pb.SourceInfo{
			Filename: "/app/origin.star",
			Data:     []byte("run(\"false\")\n"),
		},
		Ranges: []*pb.Range{{
			Start: &pb.Position{Line: 1, Character: 1},
			End:   &pb.Position{Line: 1, Character: 12},
		}},
	})

	wrapped := WrapSource(bkErr, &llb.SourceMap{
		Filename: "/app/main.py",
		Data:     []byte("def main():\n    return origin()\n"),
	}, []*pb.Range{{Start: &pb.Position{Line: 2, Character: 12}}}, WithMessage("main"))

	sources := Sources(wrapped)
	if len(sources) != 2 {
		t.Fatalf("expected 2 sources, got %d", len(sources))
	}
	if sources[0].Info.Filename != "/app/origin.star" || sources[1].Info.Filename != "/app/main.py" {
		t.Fatalf("unexpected source order: %+v", sources)
	}
}
