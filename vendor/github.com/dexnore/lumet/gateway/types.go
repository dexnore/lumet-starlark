package gateway

import (
	"context"

	"github.com/moby/buildkit/client/llb"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/frontend/subrequests"
	"github.com/moby/buildkit/frontend/subrequests/lint"
	"github.com/moby/buildkit/frontend/subrequests/outline"
	"github.com/moby/buildkit/frontend/subrequests/targets"
)

// Gateway routes a BuildKit gateway build request to an external frontend,
// a subrequest handler, or the default build handler.
type Gateway interface {
	HandleRequest(ctx context.Context, src Source, handler RequestHandler) (*gwclient.Result, bool, error)
}

// Source provides the primary frontend source map and a warning hook.
// Implementations can represent a Dockerfile, Dexfile, Starlark file, or any
// other frontend definition.
type Source interface {
	Sources() *llb.SourceMap
	WarnSources(ctx context.Context, msg string, opts gwclient.WarnOpts)
}

// SubrequestHandler defines a custom BuildKit subrequest beyond the standard
// outline, targets, and lint handlers.
type SubrequestHandler struct {
	Definition subrequests.Request
	Handle     func(ctx context.Context) (*gwclient.Result, error)
}

// RequestHandler holds the callbacks invoked by Gateway.HandleRequest.
// All fields are optional except Build when no subrequest or external frontend matches.
type RequestHandler struct {
	ExternalFrontend func(ctx context.Context, ref string) (*gwclient.Result, error)
	Outline          func(ctx context.Context) (*outline.Outline, error)
	ListTargets      func(ctx context.Context) (*targets.List, error)
	Lint             func(ctx context.Context) (*lint.LintResults, error)
	Custom           map[string]SubrequestHandler
	Build            func(ctx context.Context) (*gwclient.Result, error)
}

// Option configures a Gateway created with New.
type Option func(*gateway)

// WithFrontendDetector sets the detector used to check for external frontends.
func WithFrontendDetector(d FrontendDetector) Option {
	return func(g *gateway) {
		g.detector = d
	}
}

// WithErrorWrapper overrides how errors are wrapped with source locations.
// For example, Starlark frontends can pass an errtrace.WrapSource adapter.
func WithErrorWrapper(w SourceErrorWrapper) Option {
	return func(g *gateway) {
		if w != nil {
			g.wrapError = w
		}
	}
}

// WithEnabledCaps replaces the set of supported frontend capabilities.
func WithEnabledCaps(caps ...string) Option {
	return func(g *gateway) {
		set := make(map[string]struct{}, len(caps))
		for _, c := range caps {
			set[c] = struct{}{}
		}
		g.validateCaps = func(req string) (bool, error) {
			return ValidateCaps(req, set)
		}
	}
}

// WithCapsValidator sets a custom frontend.caps validator function.
func WithCapsValidator(fn func(req string) (forward bool, err error)) Option {
	return func(g *gateway) {
		if fn != nil {
			g.validateCaps = fn
		}
	}
}

// WithSyntaxArgKey overrides the opt key reported in external frontend errors.
func WithSyntaxArgKey(key string) Option {
	return func(g *gateway) {
		if key != "" {
			g.syntaxArgKey = key
		}
	}
}

// WithRequestIDKey overrides the opt key used to look up subrequests.
func WithRequestIDKey(key string) Option {
	return func(g *gateway) {
		if key != "" {
			g.requestIDKey = key
		}
	}
}

type gateway struct {
	client       gwclient.Client
	detector     FrontendDetector
	wrapError    SourceErrorWrapper
	validateCaps func(req string) (forward bool, err error)
	syntaxArgKey string
	requestIDKey string
}
