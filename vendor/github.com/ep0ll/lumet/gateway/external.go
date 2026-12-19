package gateway

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/distribution/reference"
	"github.com/moby/buildkit/client/llb"
	"github.com/pkg/errors"
	ocispecs "github.com/opencontainers/image-spec/specs-go/v1"
)

// detector decides whether a build should be forwarded to an external
// frontend. It knows nothing about Dockerfile or Dexfile: how the image is
// resolved, how "ourselves" is recognised and how the syntax directive is
// parsed are all injected.
type detector struct {
	opts         map[string]string
	detectSyntax SyntaxDetector
	resolver     ImageConfigResolver
	isSelf       SelfMatcher
}

// candidate returns the frontend requested by the build, or nil. It performs
// no I/O. The build-arg wins over the in-source directive, as in BuildKit.
func (d *detector) candidate(src []byte) *ExternalFrontend {
	// A forwarded build carries "cmdline"; never forward twice.
	if _, ok := d.opts[KeyCmdline]; ok {
		return nil
	}

	if arg := strings.TrimSpace(d.opts[KeySyntaxArg]); arg != "" {
		return &ExternalFrontend{Ref: strings.Fields(arg)[0], Cmdline: arg}
	}

	if d.detectSyntax != nil {
		if ref, cmdline, loc, ok := d.detectSyntax(src); ok {
			return &ExternalFrontend{Ref: ref, Cmdline: cmdline, Loc: loc}
		}
	}
	return nil
}

// isExternal reports whether fe points at a frontend other than ourselves.
// Without a resolver or SelfMatcher there is nothing to compare against, so
// every candidate is considered external.
func (d *detector) isExternal(ctx context.Context, fe *ExternalFrontend) (bool, error) {
	if d.resolver == nil || d.isSelf == nil {
		return true, nil
	}

	named, err := reference.ParseAnyReference(fe.Ref)
	if err != nil {
		return false, errors.Wrapf(err, "invalid frontend reference %q", fe.Ref)
	}

	dt, err := d.resolver.ResolveImageConfig(ctx, named.String())
	if err != nil {
		return false, errors.Wrapf(err, "failed to resolve frontend image %q", fe.Ref)
	}

	var cfg ocispecs.Image
	if err := json.Unmarshal(dt, &cfg); err != nil {
		return false, errors.Wrapf(err, "failed to parse config of frontend image %q", fe.Ref)
	}
	return !d.isSelf(cfg), nil
}

// annotate attaches the most precise location available to err: the source
// range of the directive, or the build-arg that selected the frontend.
func (fe *ExternalFrontend) annotate(err error, sm *llb.SourceMap) error {
	if fe.Loc == nil {
		return errors.Wrapf(err, "failed with %s = %s", KeySyntaxArg, fe.Cmdline)
	}
	return WrapSource(err, sm, fe.Loc)
}
