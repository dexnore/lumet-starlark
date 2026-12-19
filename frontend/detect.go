package frontend

import (
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/solver/pb"
)

const (
	// RevisionAnnotationKey is the OCI descriptor annotation used to identify
	// a lumet-starlark frontend image version.
	RevisionAnnotationKey = "io.lumet.starlark.revision"
)

// ParseSyntax reuses BuildKit's dockerfile/parser.DetectSyntax to detect a
// `# syntax=<ref>` directive and converts its source ranges to []*pb.Range.
func ParseSyntax(data []byte) (ref string, loc []*pb.Range, ok bool) {
	ref, _, ranges, ok := parser.DetectSyntax(data)
	if !ok {
		return "", nil, false
	}
	if len(ranges) > 0 {
		loc = make([]*pb.Range, 0, len(ranges))
		for _, r := range ranges {
			loc = append(loc, &pb.Range{
				Start: &pb.Position{
					Line:      int32(r.Start.Line),
					Character: int32(r.Start.Character),
				},
				End: &pb.Position{
					Line:      int32(r.End.Line),
					Character: int32(r.End.Character),
				},
			})
		}
	}
	return ref, loc, true
}
