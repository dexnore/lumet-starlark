package gateway

import (
	"github.com/moby/buildkit/client/llb"
	"github.com/moby/buildkit/solver/errdefs"
	"github.com/moby/buildkit/solver/pb"
)

// SourceErrorWrapper attaches BuildKit source metadata (and optionally custom
// error types such as a Starlark call stack) to err.
type SourceErrorWrapper func(err error, sm *llb.SourceMap, ranges []*pb.Range) error

// WrapSource is the default SourceErrorWrapper using BuildKit's errdefs.WithSource.
func WrapSource(err error, sm *llb.SourceMap, ranges []*pb.Range) error {
	if err == nil || sm == nil {
		return err
	}
	var def *pb.Definition
	if sm.Definition != nil {
		def = sm.Definition.ToPB()
	}
	return errdefs.WithSource(err, &errdefs.Source{
		Info: &pb.SourceInfo{
			Data:       sm.Data,
			Filename:   sm.Filename,
			Language:   sm.Language,
			Definition: def,
		},
		Ranges: ranges,
	})
}
