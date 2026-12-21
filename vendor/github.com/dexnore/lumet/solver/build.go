package solver

import (
	"context"
	"sync"

	"github.com/containerd/platforms"
	"github.com/dexnore/lumet/frontend/config"
	"github.com/dexnore/lumet/gateway"
	bresult "github.com/dexnore/lumet/result"
	"github.com/dexnore/lumet/sbom"
	"github.com/moby/buildkit/client/llb"
	"github.com/moby/buildkit/client/llb/sourceresolver"
	"github.com/moby/buildkit/exporter/containerimage/exptypes"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/solver/pb"
	"github.com/moby/buildkit/solver/result"
	dockerspec "github.com/moby/docker-image-spec/specs-go/v1"
	"github.com/pkg/errors"
)

// CompileResult is the output of compiling a frontend definition for a single
// target platform.
type CompileResult struct {
	State      llb.State
	Image      dockerspec.DockerOCIImage
	BaseImage  *dockerspec.DockerOCIImage
	ScanTarget *sbom.SBOMTargets
}

// CompilerFunc compiles a frontend's source into an LLB state and image config
// for the given target platform.
type CompilerFunc func(ctx context.Context, target bresult.TargetPlatform) (CompileResult, error)

// LocationExtractor extracts BuildKit source ranges from a frontend-specific
// error (e.g. a parser.LocationError or Starlark evaluation error).
type LocationExtractor func(err error) ([]*pb.Range, bool)

// BuildOptions configures Build.
type BuildOptions struct {
	Config           config.Config
	Source           gateway.Source
	WrapError        gateway.SourceErrorWrapper
	ExtractLocations LocationExtractor
	SBOMLogName      string
}

// Build compiles and solves one or more target platforms using compile,
// optionally attaches SBOM attestations, and wraps errors with source metadata.
func Build(ctx context.Context, c gwclient.Client, compile CompilerFunc, bopts BuildOptions) (res *gwclient.Result, err error) {
	wrapErr := bopts.WrapError
	if wrapErr == nil {
		wrapErr = gateway.WrapSource
	}

	defer func() {
		if err == nil || bopts.ExtractLocations == nil || bopts.Source == nil {
			return
		}
		if locs, ok := bopts.ExtractLocations(err); ok && len(locs) > 0 {
			err = wrapErr(err, bopts.Source.Sources(), locs)
		}
	}()

	opts := c.BuildOpts().Opts
	var scanner sbom.Scanner
	if bopts.Config.SBOM != nil {
		logName := bopts.SBOMLogName
		if logName == "" {
			logName = "lumet: sbom scanner"
		}
		scanner, err = sbom.CreateSBOMScanner(ctx, c, bopts.Config.SBOM.Generator, platforms.DefaultSpec(), sourceresolver.Opt{
			LogName: logName,
			ImageOpt: &sourceresolver.ResolveImageOpt{
				ResolveMode: opts["image-resolve-mode"],
			},
		}, bopts.Config.SBOM.Parameters)
		if err != nil {
			return nil, err
		}
	}

	var scanTargets sync.Map

	rb, err := bresult.New(bopts.Config).Build(ctx, func(ctx context.Context, target bresult.TargetPlatform) (gwclient.Reference, *dockerspec.DockerOCIImage, *dockerspec.DockerOCIImage, error) {
		compiled, err := compile(ctx, target)
		if err != nil {
			return nil, nil, nil, err
		}

		def, err := compiled.State.Marshal(ctx)
		if err != nil {
			return nil, nil, nil, errors.Wrapf(err, "failed to marshal LLB definition")
		}

		r, err := c.Solve(ctx, gwclient.SolveRequest{
			Definition:   def.ToPB(),
			CacheImports: bopts.Config.CacheImports,
		})
		if err != nil {
			return nil, nil, nil, err
		}

		ref, err := r.SingleRef()
		if err != nil {
			return nil, nil, nil, err
		}

		p := platforms.Normalize(target.Requested())
		scanTargets.Store(platforms.FormatAll(p), compiled.ScanTarget)

		img := compiled.Image
		return ref, &img, compiled.BaseImage, nil
	})
	if err != nil {
		return nil, err
	}

	if scanner != nil {
		if err := rb.EachPlatform(ctx, func(ctx context.Context, p exptypes.Platform) error {
			id := p.ID
			v, ok := scanTargets.Load(id)
			if !ok || v == nil {
				return errors.Errorf("no scan targets for %s", id)
			}
			target, ok := v.(*sbom.SBOMTargets)
			if !ok {
				return errors.Errorf("invalid scan targets for %T", v)
			}

			var constraints []llb.ConstraintsOpt
			if target.IgnoreCache {
				constraints = append(constraints, llb.IgnoreCache)
			}
			att, err := scanner(ctx, id, target.Core, target.Extras, constraints...)
			if err != nil {
				return err
			}

			attSolve, err := result.ConvertAttestation(&att, func(st *llb.State) (gwclient.Reference, error) {
				def, err := st.Marshal(ctx)
				if err != nil {
					return nil, err
				}
				r, err := c.Solve(ctx, gwclient.SolveRequest{
					Definition: def.ToPB(),
				})
				if err != nil {
					return nil, err
				}
				return r.Ref, nil
			})
			if err != nil {
				return err
			}
			rb.AddAttestation(id, *attSolve)
			return nil
		}); err != nil {
			return nil, err
		}
	}

	return rb.Finalize()
}
