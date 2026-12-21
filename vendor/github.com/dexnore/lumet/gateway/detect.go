package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/distribution/reference"
	"github.com/moby/buildkit/client/llb/sourceresolver"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/solver/pb"
	ocispecs "github.com/opencontainers/image-spec/specs-go/v1"
)

// ExternalFrontendRef describes a detected external frontend reference and its
// optional source locations within the input file.
type ExternalFrontendRef struct {
	Ref string
	Loc []*pb.Range
}

// FrontendDetector inspects the client build options and raw source data to
// determine whether the build should be forwarded to an external frontend.
type FrontendDetector func(ctx context.Context, client gwclient.Client, data []byte) (ExternalFrontendRef, bool)

// SyntaxParser extracts a frontend image reference and optional source ranges
// from raw source bytes (e.g. a `# syntax=...` directive).
type SyntaxParser func(data []byte) (ref string, loc []*pb.Range, ok bool)

// IsExternalFunc decides whether the given candidate frontend reference refers
// to an external frontend rather than the current one.
type IsExternalFunc func(ctx context.Context, client gwclient.Client, candidate ExternalFrontendRef) (bool, error)

// NewSyntaxDetector returns a FrontendDetector that checks:
//  1. the "cmdline" opt (if already set, returns false so forwarding does not loop),
//  2. the syntaxArgKey opt (defaults to KeySyntaxArg), and
//  3. parse(data) if provided.
//
// Any candidate ref is verified with isExternal (if non-nil); if isExternal is nil,
// any parsed candidate is treated as external.
func NewSyntaxDetector(syntaxArgKey string, parse SyntaxParser, isExternal IsExternalFunc) FrontendDetector {
	if syntaxArgKey == "" {
		syntaxArgKey = KeySyntaxArg
	}
	return func(ctx context.Context, client gwclient.Client, data []byte) (ExternalFrontendRef, bool) {
		opts := client.BuildOpts().Opts
		if v, ok := opts[KeyCmdline]; ok {
			return ExternalFrontendRef{Ref: v}, false
		}

		var candidate ExternalFrontendRef
		if cmdline, ok := opts[syntaxArgKey]; ok {
			p := strings.SplitN(strings.TrimSpace(cmdline), " ", 2)
			candidate = ExternalFrontendRef{Ref: p[0]}
		} else if parse != nil {
			ref, loc, ok := parse(data)
			if !ok {
				return ExternalFrontendRef{}, false
			}
			candidate = ExternalFrontendRef{Ref: ref, Loc: loc}
		} else {
			return ExternalFrontendRef{}, false
		}

		if isExternal == nil {
			return candidate, true
		}
		ok, err := isExternal(ctx, client, candidate)
		if err != nil || !ok {
			return ExternalFrontendRef{}, false
		}
		return candidate, true
	}
}

// IsExternalByAnnotation returns an IsExternalFunc that resolves the candidate
// image config and treats it as external when the OCI descriptor annotation
// annotationKey does not equal selfVersion.
func IsExternalByAnnotation(annotationKey, selfVersion, resolveMode string) IsExternalFunc {
	return func(ctx context.Context, client gwclient.Client, candidate ExternalFrontendRef) (bool, error) {
		ref, err := reference.ParseAnyReference(candidate.Ref)
		if err != nil {
			return false, err
		}
		_, _, image, err := client.ResolveImageConfig(ctx, ref.String(), sourceresolver.Opt{
			LogName: fmt.Sprintf("detecting %s: is external frontend?", candidate.Ref),
			ImageOpt: &sourceresolver.ResolveImageOpt{
				ResolveMode: resolveMode,
			},
		})
		if err != nil {
			return false, err
		}
		var desc ocispecs.Descriptor
		if err := json.Unmarshal(image, &desc); err != nil {
			return false, err
		}
		return desc.Annotations[annotationKey] != selfVersion, nil
	}
}
