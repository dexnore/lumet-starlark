// Package gateway routes a BuildKit frontend request: forwarding to an
// external frontend image (`# syntax=` / BUILDKIT_SYNTAX), answering
// subrequests (outline, targets, lint, describe) or running the regular build.
//
// The package is frontend agnostic. Frontend specific behaviour is supplied
// through RequestHandler and Options. Wiring for Dexfile lives in dexfile.go
// (ForDexfile); any other frontend does the same, for example:
//
//	gw := gateway.New(c.BuildOpts().Opts,
//		gateway.WithImageConfigResolver(myResolver),
//		gateway.WithSelfMatcher(func(cfg ocispecs.Image) bool {
//			return cfg.Config.Labels["io.example.frontend.revision"] == myVersion
//		}),
//	)
//
//	res, _, err := gw.HandleRequest(ctx, src.SourceMap, gateway.RequestHandler{
//		ExternalFrontend: forward,
//		Outline:          outline,
//		ListTargets:      listTargets,
//		Lint:             lint,
//		Build:            build,
//	})
package gateway
