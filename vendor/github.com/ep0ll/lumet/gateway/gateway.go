package gateway

import (
	"context"

	"github.com/moby/buildkit/client/llb"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/solver/errdefs"
	"github.com/pkg/errors"
)

type config struct {
	caps         CapabilitySet
	detectSyntax SyntaxDetector
	resolver     ImageConfigResolver
	isSelf       SelfMatcher
}

// Option customises a Gateway.
type Option func(*config)

// WithCapabilities replaces the supported capability set
// (default: DefaultCapabilities).
func WithCapabilities(caps CapabilitySet) Option {
	return func(c *config) { c.caps = caps }
}

// WithSyntaxDetector replaces how the frontend reference is read from the
// build source (default: parser.DetectSyntax, i.e. `# syntax=ref`).
func WithSyntaxDetector(d SyntaxDetector) Option {
	return func(c *config) { c.detectSyntax = d }
}

// WithImageConfigResolver enables checking whether a requested frontend is
// ourselves. Without it every requested frontend is forwarded.
func WithImageConfigResolver(r ImageConfigResolver) Option {
	return func(c *config) { c.resolver = r }
}

// WithSelfMatcher tells the gateway how to recognise its own frontend image.
func WithSelfMatcher(m SelfMatcher) Option {
	return func(c *config) { c.isSelf = m }
}

type gateway struct {
	opts     map[string]string
	caps     CapabilitySet
	detector *detector
}

// New creates a Gateway for a build with the given BuildKit build options
// (gwclient.Client.BuildOpts().Opts).
func New(buildOpts map[string]string, options ...Option) Gateway {
	cfg := config{
		caps:         DefaultCapabilities(),
		detectSyntax: parser.DetectSyntax,
	}
	for _, o := range options {
		o(&cfg)
	}

	return &gateway{
		opts: buildOpts,
		caps: cfg.caps,
		detector: &detector{
			opts:         buildOpts,
			detectSyntax: cfg.detectSyntax,
			resolver:     cfg.resolver,
			isSelf:       cfg.isSelf,
		},
	}
}

func (g *gateway) HandleRequest(ctx context.Context, sm *llb.SourceMap, h RequestHandler) (*gwclient.Result, bool, error) {
	allowForward, capsErr := g.caps.Validate(g.opts[KeyFrontendCaps])
	if capsErr != nil && !allowForward {
		return nil, false, capsErr
	}

	// Forwarding comes first: an unsupported "+forward" capability may be
	// satisfied by the external frontend.
	if res, handled, err := g.forward(ctx, sm, h); handled || err != nil {
		return res, handled, err
	}

	if capsErr != nil {
		return nil, false, capsErr
	}

	if req := g.opts[KeyRequestID]; req != "" {
		res, handled, err := h.runSubrequest(ctx, req)
		if handled || err != nil {
			return res, handled, err
		}
	}

	if h.Build == nil {
		return nil, false, errors.New("gateway: no build handler configured")
	}
	res, err := h.Build(ctx)
	return res, false, err
}

// forward hands the build to an external frontend if one is requested and it
// is not ourselves. handled=false with a nil error means "carry on locally".
func (g *gateway) forward(ctx context.Context, sm *llb.SourceMap, h RequestHandler) (*gwclient.Result, bool, error) {
	if h.ExternalFrontend == nil {
		return nil, false, nil
	}

	var src []byte
	if sm != nil {
		src = sm.Data
	}

	fe := g.detector.candidate(src)
	if fe == nil {
		return nil, false, nil
	}

	external, err := g.detector.isExternal(ctx, fe)
	if err != nil {
		return nil, false, fe.annotate(err, sm)
	}
	if !external {
		return nil, false, nil
	}

	res, err := h.ExternalFrontend(ctx, *fe)
	if err != nil && len(errdefs.Sources(err)) == 0 {
		return nil, false, fe.annotate(err, sm)
	}
	// Errors that already carry a source location are returned as-is.
	// (The previous implementation dropped them and reported success.)
	return res, true, err
}
