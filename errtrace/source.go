// Package errtrace provides error wrapping and programming-language-style
// propagation traces inspired by BuildKit's errdefs.WithSource and
// dockerfile/builder.wrapSource.
//
// It directly reuses BuildKit's pb.Range, pb.Position, pb.SourceInfo,
// errdefs.Source, and llb.SourceMap types, as well as go.starlark.net/starlark's
// CallFrame, CallStack, and EvalError types for frame representation and
// error propagation.
package errtrace

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/moby/buildkit/client/llb"
	"github.com/moby/buildkit/solver/errdefs"
	pb "github.com/moby/buildkit/solver/pb"
	"github.com/moby/buildkit/util/grpcerrors"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// SourceError wraps an underlying error with BuildKit source metadata and a
// Starlark CallStack captured at the moment the error was wrapped.
type SourceError struct {
	*errdefs.Source
	err       error
	callStack starlark.CallStack
	message   string
}

// Option customizes a SourceError created by WithSource or WrapSource.
type Option func(*SourceError)

// WithCallStack attaches a Starlark CallStack (e.g. from thread.CallStack())
// to the SourceError.
func WithCallStack(cs starlark.CallStack) Option {
	return func(e *SourceError) {
		if len(cs) > 0 {
			cp := make(starlark.CallStack, len(cs))
			copy(cp, cs)
			e.callStack = cp
		}
	}
}

// WithMessage attaches a contextual message to the SourceError.
func WithMessage(msg string) Option {
	return func(e *SourceError) {
		e.message = msg
	}
}

// WithSource wraps err with the given BuildKit errdefs.Source metadata.
// If err is nil, WithSource returns nil.
func WithSource(err error, src *errdefs.Source, opts ...Option) error {
	if err == nil {
		return nil
	}
	se := &SourceError{
		Source: src,
		err:    err,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(se)
		}
	}
	return se
}

// WrapSource converts an llb.SourceMap and BuildKit []*pb.Range into an
// *errdefs.Source and wraps err with it. If err is nil, it returns nil.
// If sm is nil, err is returned unchanged.
func WrapSource(err error, sm *llb.SourceMap, ranges []*pb.Range, opts ...Option) error {
	if err == nil {
		return nil
	}
	if sm == nil {
		return err
	}
	var def *pb.Definition
	if sm.Definition != nil {
		def = sm.Definition.ToPB()
	}
	s := &errdefs.Source{
		Info: &pb.SourceInfo{
			Data:       sm.Data,
			Filename:   sm.Filename,
			Language:   sm.Language,
			Definition: def,
		},
		Ranges: ranges,
	}
	return WithSource(err, s, opts...)
}

// Error implements the error interface.
func (e *SourceError) Error() string {
	if e.message != "" {
		return fmt.Sprintf("%s: %v", e.message, e.err)
	}
	return e.err.Error()
}

// Unwrap returns the wrapped error.
func (e *SourceError) Unwrap() error {
	return e.err
}

// CallStack returns the Starlark CallStack attached to this SourceError, if any.
func (e *SourceError) CallStack() starlark.CallStack {
	return e.callStack
}

// ToProto exposes the underlying BuildKit Source proto for gRPC error transport.
func (e *SourceError) ToProto() grpcerrors.TypedErrorProto {
	return e.Source
}

// Sources returns all errdefs.Source entries attached along the error chain,
// ordered from innermost (origin) to outermost (caller).
func Sources(err error) []*errdefs.Source {
	var out []*errdefs.Source
	var se *SourceError
	if errors.As(err, &se) {
		out = Sources(se.Unwrap())
		if se.Source != nil {
			out = append(out, se.Source.CloneVT())
		}
		return out
	}
	var es *errdefs.SourceError
	if errors.As(err, &es) {
		out = Sources(es.Unwrap())
		if es.Source != nil {
			out = append(out, es.CloneVT())
		}
	}
	return out
}

// CallStack extracts a starlark.CallStack from err, checking for:
//   - *starlark.EvalError (using its CallStack directly)
//   - *SourceError (using its attached CallStack or deriving a CallFrame from its errdefs.Source)
//   - *errdefs.SourceError (deriving a CallFrame from its pb.SourceInfo and pb.Range)
//
// Frames are returned outermost-first to match starlark.CallStack conventions.
func CallStack(err error) starlark.CallStack {
	var stack starlark.CallStack
	for err != nil {
		switch e := err.(type) {
		case *starlark.EvalError:
			if len(e.CallStack) > 0 {
				return e.CallStack
			}
			err = e.Unwrap()
		case *SourceError:
			if len(e.callStack) > 0 {
				return e.callStack
			}
			if fr, ok := callFrameFromSource(e.Source, e.message); ok {
				stack = append(stack, fr)
			}
			err = e.Unwrap()
		case *errdefs.SourceError:
			if fr, ok := callFrameFromSource(e.Source, ""); ok {
				stack = append(stack, fr)
			}
			err = e.Unwrap()
		default:
			err = errors.Unwrap(err)
		}
	}
	return stack
}

// FormatTrace renders err as a programming-language-style error propagation
// trace using BuildKit source locations and Starlark's CallStack/CallFrame.
func FormatTrace(err error) string {
	if err == nil {
		return ""
	}
	var b strings.Builder
	_ = Print(&b, err)
	return b.String()
}

// Print writes a programming-language-style error propagation trace to w.
func Print(w io.Writer, err error) error {
	if err == nil {
		return nil
	}
	if _, e := fmt.Fprintf(w, "error: %s\n", rootError(err).Error()); e != nil {
		return e
	}

	sources := Sources(err)
	if len(sources) > 0 {
		if _, e := fmt.Fprint(w, "\npropagation trace (origin -> caller):\n"); e != nil {
			return e
		}
		for i, s := range sources {
			label := "via"
			if i == 0 {
				label = "origin"
			}
			loc := formatSourceLocation(s)
			if _, e := fmt.Fprintf(w, "  [%s] %s\n", label, loc); e != nil {
				return e
			}
			if line := sourceLine(s); line != "" {
				if _, e := fmt.Fprintf(w, "      %s\n", line); e != nil {
					return e
				}
			}
		}
	}

	if cs := CallStack(err); len(cs) > 0 {
		if _, e := fmt.Fprintf(w, "\n%s", cs.String()); e != nil {
			return e
		}
	}
	return nil
}

func rootError(err error) error {
	for {
		u := errors.Unwrap(err)
		if u == nil {
			return err
		}
		err = u
	}
}

func callFrameFromSource(s *errdefs.Source, name string) (starlark.CallFrame, bool) {
	if s == nil || s.Info == nil {
		return starlark.CallFrame{}, false
	}
	if name == "" {
		name = "<toplevel>"
	}
	var line, col int32
	if len(s.Ranges) > 0 && s.Ranges[0].Start != nil {
		line = s.Ranges[0].Start.Line
		col = s.Ranges[0].Start.Character
	}
	filename := s.Info.Filename
	pos := syntax.MakePosition(&filename, line, col)
	return starlark.CallFrame{
		Name: name,
		Pos:  pos,
	}, true
}

func formatSourceLocation(s *errdefs.Source) string {
	if s == nil || s.Info == nil {
		return "<unknown>"
	}
	loc := s.Info.Filename
	if len(s.Ranges) > 0 && s.Ranges[0].Start != nil {
		p := s.Ranges[0].Start
		if p.Line > 0 {
			if p.Character > 0 {
				loc = fmt.Sprintf("%s:%d:%d", s.Info.Filename, p.Line, p.Character)
			} else {
				loc = fmt.Sprintf("%s:%d", s.Info.Filename, p.Line)
			}
		}
	}
	return loc
}

func sourceLine(s *errdefs.Source) string {
	if s == nil || s.Info == nil || len(s.Info.Data) == 0 || len(s.Ranges) == 0 || s.Ranges[0].Start == nil {
		return ""
	}
	line := int(s.Ranges[0].Start.Line)
	if line < 1 {
		return ""
	}
	lines := strings.Split(string(s.Info.Data), "\n")
	if line > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[line-1])
}
