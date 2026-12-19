package gateway

import (
	"github.com/moby/buildkit/client/llb"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/solver/errdefs"
	"github.com/moby/buildkit/solver/pb"
)

// WrapSource attaches the given source ranges to err so BuildKit can print
// the offending lines. It returns err untouched when there is no source map.
func WrapSource(err error, sm *llb.SourceMap, ranges []parser.Range) error {
	if sm == nil {
		return err
	}

	info := &pb.SourceInfo{
		Data:     sm.Data,
		Filename: sm.Filename,
		Language: sm.Language,
	}
	if sm.Definition != nil {
		info.Definition = sm.Definition.ToPB()
	}

	s := &errdefs.Source{
		Info:   info,
		Ranges: make([]*pb.Range, 0, len(ranges)),
	}
	for _, r := range ranges {
		s.Ranges = append(s.Ranges, &pb.Range{
			Start: &pb.Position{Line: int32(r.Start.Line), Character: int32(r.Start.Character)},
			End:   &pb.Position{Line: int32(r.End.Line), Character: int32(r.End.Character)},
		})
	}
	return errdefs.WithSource(err, s)
}
