package gateway

import (
	"context"

	"github.com/moby/buildkit/client/llb"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/frontend/subrequests/convertllb"
	lint "github.com/moby/buildkit/frontend/subrequests/lint"
	outline "github.com/moby/buildkit/frontend/subrequests/outline"
	targets "github.com/moby/buildkit/frontend/subrequests/targets"
	ocispecs "github.com/opencontainers/image-spec/specs-go/v1"
)

// Gateway routes a build request to the right place: an external frontend
// image, a subrequest (outline/targets/lint/describe) or the regular build.
type Gateway interface {
	// HandleRequest returns handled=true when res is the final answer
	// (forwarded build or subrequest). handled=false with a nil error means
	// the request was a regular build and RequestHandler.Build produced res.
	HandleRequest(ctx context.Context, sm *llb.SourceMap, h RequestHandler) (res *gwclient.Result, handled bool, err error)
}

// RequestHandler holds the frontend specific behaviour. Every field is
// optional except Build; a nil subrequest handler means "not supported".
type RequestHandler struct {
	ExternalFrontend func(ctx context.Context, fe ExternalFrontend) (*gwclient.Result, error)
	Outline          func(ctx context.Context) (*outline.Outline, error)
	ListTargets      func(ctx context.Context) (*targets.List, error)
	Lint             func(ctx context.Context) (*lint.LintResults, error)
	ConvertLLB       func(ctx context.Context) (*convertllb.Result, error)
	AllowOther       bool
	Build            func(ctx context.Context) (*gwclient.Result, error)
}

// ExternalFrontend describes a frontend selected through a `# syntax=`
// directive or the BUILDKIT_SYNTAX build-arg.
type ExternalFrontend struct {
	Ref     string         // image reference
	Cmdline string         // full directive value (ref + optional arguments)
	Loc     []parser.Range // directive location; nil when it came from a build-arg
}

// ImageConfigResolver fetches the raw OCI image config of ref.
type ImageConfigResolver interface {
	ResolveImageConfig(ctx context.Context, ref string) ([]byte, error)
}

// ImageConfigResolverFunc adapts a function to ImageConfigResolver.
type ImageConfigResolverFunc func(ctx context.Context, ref string) ([]byte, error)

func (f ImageConfigResolverFunc) ResolveImageConfig(ctx context.Context, ref string) ([]byte, error) {
	return f(ctx, ref)
}

// SelfMatcher reports whether cfg belongs to the running frontend itself.
// Requests pointing at ourselves are built locally instead of forwarded.
type SelfMatcher func(cfg ocispecs.Image) bool

// SyntaxDetector extracts the frontend reference from the build source.
// parser.DetectSyntax satisfies it.
type SyntaxDetector func(src []byte) (ref, cmdline string, loc []parser.Range, ok bool)
