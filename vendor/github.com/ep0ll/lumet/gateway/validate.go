package gateway

import (
	"strings"

	"github.com/moby/buildkit/solver/errdefs"
	"github.com/moby/buildkit/util/grpcerrors"
	"github.com/moby/buildkit/util/stack"
	"google.golang.org/grpc/codes"
)

// CapabilitySet is the set of frontend capabilities a frontend implements.
type CapabilitySet map[string]struct{}

// NewCapabilitySet builds a set from capability names.
func NewCapabilitySet(caps ...string) CapabilitySet {
	s := make(CapabilitySet, len(caps))
	for _, c := range caps {
		s[c] = struct{}{}
	}
	return s
}

// DefaultCapabilities returns the capabilities every BuildKit frontend built
// on this package supports. A fresh set is returned on each call so callers
// can extend it without affecting others.
func DefaultCapabilities() CapabilitySet {
	return NewCapabilitySet(
		"moby.buildkit.frontend.inputs",
		"moby.buildkit.frontend.subrequests",
		"moby.buildkit.frontend.contexts",
	)
}

// Validate checks a comma separated capability request (the value of
// "frontend.caps"), e.g. "moby.buildkit.frontend.inputs,foo+forward".
//
// err is non-nil when at least one capability is unsupported. forward is true
// when every unsupported capability carries the "+forward" modifier, meaning
// the request may still succeed if forwarded to an external frontend.
func (s CapabilitySet) Validate(req string) (forward bool, err error) {
	for c := range strings.SplitSeq(req, ",") {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		name, mods, _ := strings.Cut(c, "+")
		if _, ok := s[name]; ok {
			continue
		}
		err = stack.Enable(grpcerrors.WrapCode(errdefs.NewUnsupportedFrontendCapError(name), codes.Unimplemented))
		if !hasModifier(mods, "forward") {
			return false, err
		}
		forward = true
	}
	return forward, err
}

func hasModifier(mods, want string) bool {
	for m := range strings.SplitSeq(mods, "+") {
		if m == want {
			return true
		}
	}
	return false
}
