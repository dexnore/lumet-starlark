package gateway

import (
	"maps"
	"strings"

	"github.com/moby/buildkit/solver/errdefs"
	"github.com/moby/buildkit/util/grpcerrors"
	"github.com/moby/buildkit/util/stack"
	"google.golang.org/grpc/codes"
)

// DefaultEnabledCaps returns a copy of the default BuildKit frontend capabilities
// supported by a standard gateway.
func DefaultEnabledCaps() map[string]struct{} {
	return map[string]struct{}{
		"moby.buildkit.frontend.inputs":      {},
		"moby.buildkit.frontend.subrequests": {},
		"moby.buildkit.frontend.contexts":    {},
	}
}

// ValidateCaps checks the comma-separated frontend.caps value against enabled.
// If an unsupported capability includes "+forward", forward is returned as true
// along with the unimplemented error so callers can choose to forward to an
// external frontend.
func ValidateCaps(req string, enabled map[string]struct{}) (forward bool, err error) {
	if req == "" {
		return false, nil
	}
	for c := range strings.SplitSeq(req, ",") {
		parts := strings.SplitN(c, "+", 2)
		if _, ok := enabled[parts[0]]; !ok {
			err = stack.Enable(grpcerrors.WrapCode(errdefs.NewUnsupportedFrontendCapError(parts[0]), codes.Unimplemented))
			if strings.Contains(c, "+forward") {
				forward = true
			} else {
				return false, err
			}
		}
	}
	return forward, err
}

func cloneCaps(src map[string]struct{}) map[string]struct{} {
	dst := make(map[string]struct{}, len(src))
	maps.Copy(dst, src)
	return dst
}
