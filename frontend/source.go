package frontend

import (
	"context"

	"github.com/moby/buildkit/client/llb"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
)

// Source wraps a Starlark entrypoint's LLB SourceMap and satisfies
// github.com/dexnore/lumet/gateway.Source.
type Source struct {
	sm     *llb.SourceMap
	client gwclient.Client
}

// NewSource constructs a Source for the given filename, raw bytes, and client.
func NewSource(client gwclient.Client, filename string, data []byte) *Source {
	return &Source{
		sm:     llb.NewSourceMap(nil, filename, "starlark", data),
		client: client,
	}
}

// Sources returns the underlying LLB SourceMap.
func (s *Source) Sources() *llb.SourceMap {
	if s == nil {
		return nil
	}
	return s.sm
}

// WarnSources forwards source warnings to BuildKit when supported by the client.
func (s *Source) WarnSources(ctx context.Context, msg string, opts gwclient.WarnOpts) {
	if s == nil || s.client == nil || s.sm == nil || s.sm.Definition == nil {
		return
	}
	dgst, err := s.sm.Definition.Head()
	if err != nil {
		return
	}
	_ = s.client.Warn(ctx, dgst, msg, opts)
}
