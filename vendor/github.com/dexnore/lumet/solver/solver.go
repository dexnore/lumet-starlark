package solver

import (
	"context"

	"github.com/dexnore/lumet/frontend"
	"github.com/dexnore/lumet/gateway"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
)

// Frontend supplies the source definition and request handlers for a specific
// build frontend (e.g. Dexfile, Starlark, or any custom DSL).
type Frontend interface {
	Source(ctx context.Context) (gateway.Source, error)
	Handler(ctx context.Context, src gateway.Source) (gateway.RequestHandler, error)
}

// Solver orchestrates resolving a frontend's source, configuring a gateway,
// and dispatching incoming BuildKit requests.
type Solver struct {
	client     frontend.Client
	fe         Frontend
	gwOpts     []gateway.Option
	useForward bool
}

// Option configures a Solver created with New.
type Option func(*Solver)

// WithGatewayOptions appends options passed to gateway.New.
func WithGatewayOptions(opts ...gateway.Option) Option {
	return func(s *Solver) {
		s.gwOpts = append(s.gwOpts, opts...)
	}
}

// WithDefaultForwarder sets handler.ExternalFrontend to ForwardGateway when
// the frontend does not provide one itself.
func WithDefaultForwarder() Option {
	return func(s *Solver) {
		s.useForward = true
	}
}

// New creates a frontend-agnostic Solver.
func New(client frontend.Client, fe Frontend, opts ...Option) *Solver {
	s := &Solver{
		client: client,
		fe:     fe,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

// Client returns the underlying frontend.Client.
func (s *Solver) Client() frontend.Client {
	return s.client
}

// Solve loads the frontend source, constructs its RequestHandler, and routes
// the request through gateway.HandleRequest.
func (s *Solver) Solve(ctx context.Context) (*gwclient.Result, error) {
	src, err := s.fe.Source(ctx)
	if err != nil {
		return nil, err
	}

	handler, err := s.fe.Handler(ctx, src)
	if err != nil {
		return nil, err
	}

	if s.useForward && handler.ExternalFrontend == nil {
		handler.ExternalFrontend = func(ctx context.Context, ref string) (*gwclient.Result, error) {
			return ForwardGateway(ctx, s.client, ref)
		}
	}

	gway := gateway.New(s.client, s.gwOpts...)
	res, handled, err := gway.HandleRequest(ctx, src, handler)
	if handled && err == nil {
		return res, nil
	}
	return res, err
}
