package solver

import (
	"context"
	"sync"

	"github.com/containerd/platforms"
	"github.com/ep0ll/lumet/frontend"
	"github.com/ep0ll/lumet/gateway"
	bresult "github.com/ep0ll/lumet/result"
	"github.com/ep0ll/lumet/sbom"
	"github.com/moby/buildkit/client/llb"
	"github.com/moby/buildkit/client/llb/sourceresolver"
	"github.com/moby/buildkit/exporter/containerimage/exptypes"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/solver/result"
	dockerspec "github.com/moby/docker-image-spec/specs-go/v1"
	ocispecs "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/pkg/errors"
)

// Build compiles and solves every requested platform using comp, then
// attaches SBOM attestations when configured.
//
// sm is optional: when non-nil, parser location errors are decorated with
// source context. Programmatic frontends (e.g. lumet) pass nil.
func Build(ctx context.Context, c frontend.Client, comp Compiler, sm *llb.SourceMap) (res *gwclient.Result, err error) {
	defer func() { err = attachSource(err, sm) }()

	cfg := c.Config()

	scanner, err := newScanner(ctx, c)
	if err != nil {
		return nil, err
	}

	targets := &scanTargets{m: map[string]*sbom.SBOMTargets{}}

	rb, err := bresult.New(cfg).Build(ctx, func(ctx context.Context, target bresult.TargetPlatform) (gwclient.Reference, *dockerspec.DockerOCIImage, *dockerspec.DockerOCIImage, error) {
		out, err := comp.Compile(ctx, target.Platform, target.Index)
		if err != nil {
			return nil, nil, nil, err
		}
		if out == nil {
			return nil, nil, nil, errors.New("compiler returned no result")
		}
		ref, err := solveState(ctx, c, out.State, cfg.CacheImports)
		if err != nil {
			return nil, nil, nil, err
		}
		targets.put(target.Platform, out.SBOM)
		return ref, out.Image, out.BaseImage, nil
	})
	if err != nil {
		return nil, err
	}

	if scanner != nil {
		err := rb.EachPlatform(ctx, func(ctx context.Context, p exptypes.Platform) error {
			target := targets.get(p.ID)
			if target == nil {
				return errors.Errorf("no scan targets for %s", p.ID)
			}

			var opts []llb.ConstraintsOpt
			if target.IgnoreCache {
				opts = append(opts, llb.IgnoreCache)
			}
			att, err := scanner(ctx, p.ID, target.Core, target.Extras, opts...)
			if err != nil {
				return err
			}

			attSolve, err := result.ConvertAttestation(&att, func(st *llb.State) (gwclient.Reference, error) {
				return solveState(ctx, c, *st, nil)
			})
			if err != nil {
				return err
			}
			rb.AddAttestation(p.ID, *attSolve)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	return rb.Finalize()
}

type stateSolver interface {
	Solve(context.Context, gwclient.SolveRequest) (*gwclient.Result, error)
}

func solveState(ctx context.Context, c stateSolver, st llb.State, caches []gwclient.CacheOptionsEntry) (gwclient.Reference, error) {
	def, err := st.Marshal(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal LLB definition")
	}
	r, err := c.Solve(ctx, gwclient.SolveRequest{
		Definition:   def.ToPB(),
		CacheImports: caches,
	})
	if err != nil {
		return nil, err
	}
	return r.SingleRef()
}

func newScanner(ctx context.Context, c frontend.Client) (sbom.Scanner, error) {
	cfg := c.Config()
	if cfg.SBOM == nil {
		return nil, nil
	}
	scannerPlatform := platforms.DefaultSpec()
	if len(cfg.BuildPlatforms) > 0 {
		scannerPlatform = cfg.BuildPlatforms[0]
	}
	// TODO: scanner should pass policy
	return sbom.CreateSBOMScanner(ctx, c, cfg.SBOM.Generator, scannerPlatform, sourceresolver.Opt{
		LogName: "lumet: sbom scanner",
		ImageOpt: &sourceresolver.ResolveImageOpt{
			ResolveMode: c.BuildOpts().Opts["image-resolve-mode"],
			Platform:    &scannerPlatform,
		},
	}, cfg.SBOM.Parameters)
}

// scanTargets is a typed, mutex-guarded replacement for the old sync.Map.
// Platforms are compiled concurrently by bresult.Build.
type scanTargets struct {
	mu sync.Mutex
	m  map[string]*sbom.SBOMTargets
}

func platformKey(p *ocispecs.Platform) string {
	v := platforms.DefaultSpec()
	if p != nil {
		v = *p
	}
	return platforms.FormatAll(platforms.Normalize(v))
}

func (t *scanTargets) put(p *ocispecs.Platform, tg *sbom.SBOMTargets) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.m[platformKey(p)] = tg
}

func (t *scanTargets) get(id string) *sbom.SBOMTargets {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[id]
}

func attachSource(err error, sm *llb.SourceMap) error {
	var el *parser.LocationError
	if err == nil || sm == nil || !errors.As(err, &el) {
		return err
	}
	for _, l := range el.Locations {
		err = gateway.WrapSource(err, sm, l)
	}
	return err
}
