package solver

import (
	"context"

	"github.com/ep0ll/lumet/frontend"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/pkg/errors"
)

// Solver drives a build through a pluggable Frontend. Use WithFrontend to plug
// in e.g. the lumet instructions frontend (see package solver/lumet).
type Solver struct {
	client  frontend.Client
	factory FrontendFactory
}

// Option configures a Solver.
type Option func(*Solver)

// WithFrontend sets the frontend factory used by Solver.
func WithFrontend(f FrontendFactory) Option {
	return func(s *Solver) {
		if f != nil {
			s.factory = f
		}
	}
}

func New(client frontend.Client, opts ...Option) (*Solver, error) {
	if client == nil {
		return nil, errors.New("solver: client is nil")
	}
	s := &Solver{client: client}
	for _, o := range opts {
		o(s)
	}
	return s, nil
}

func (s *Solver) Client() frontend.Client { return s.client }

func (s *Solver) Solve(ctx context.Context) (*gwclient.Result, error) {
	if s.factory == nil {
		return nil, errors.New("solver: no frontend configured")
	}
	f, err := s.factory(ctx, s)
	if err != nil {
		return nil, err
	}
	return f.Handle(ctx)
}
