package gateway

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/moby/buildkit/client/llb"
	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/frontend/subrequests"
	"github.com/moby/buildkit/frontend/subrequests/lint"
	"github.com/moby/buildkit/frontend/subrequests/outline"
	"github.com/moby/buildkit/frontend/subrequests/targets"
	"github.com/moby/buildkit/solver/errdefs"
	"github.com/pkg/errors"
)

// New creates a frontend-agnostic Gateway bound to client.
func New(client gwclient.Client, opts ...Option) Gateway {
	defaultCaps := cloneCaps(DefaultEnabledCaps())
	g := &gateway{
		client:    client,
		wrapError: WrapSource,
		validateCaps: func(req string) (bool, error) {
			return ValidateCaps(req, defaultCaps)
		},
		syntaxArgKey: KeySyntaxArg,
		requestIDKey: KeyRequestID,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(g)
		}
	}
	return g
}

// HandleRequest validates requested capabilities, checks for an external
// frontend, dispatches subrequests (including describe, outline, targets, lint,
// and any custom subrequests), and otherwise calls handler.Build.
//
// The returned boolean is true when the request was handled by an external
// frontend or a subrequest rather than handler.Build.
func (g *gateway) HandleRequest(ctx context.Context, src Source, handler RequestHandler) (res *gwclient.Result, handled bool, err error) {
	opts := g.client.BuildOpts().Opts
	allowForward, capsError := g.validateCaps(opts[KeyFrontendCaps])
	if !allowForward && capsError != nil {
		return nil, false, capsError
	}

	var sm *llb.SourceMap
	if src != nil {
		sm = src.Sources()
	}

	if g.detector != nil && handler.ExternalFrontend != nil {
		var data []byte
		if sm != nil {
			data = sm.Data
		}
		if ext, ok := g.detector(ctx, g.client, data); ok {
			res, err := handler.ExternalFrontend(ctx, ext.Ref)
			if err != nil && len(errdefs.Sources(err)) == 0 {
				if len(ext.Loc) == 0 {
					return nil, false, errors.Wrapf(err, "failed with %s = %s", g.syntaxArgKey, ext.Ref)
				}
				return nil, false, g.wrapError(err, sm, ext.Loc)
			}
			return res, true, err
		}
	}

	if capsError != nil {
		return nil, false, capsError
	}

	if req, ok := opts[g.requestIDKey]; ok {
		switch req {
		case subrequests.RequestSubrequestsDescribe:
			res, err := describe(handler)
			return res, true, err
		case outline.SubrequestsOutlineDefinition.Name:
			if f := handler.Outline; f != nil {
				o, err := f(ctx)
				if err != nil {
					return nil, false, err
				}
				if o == nil {
					return nil, true, nil
				}
				res, err := o.ToResult()
				return res, true, err
			}
		case targets.SubrequestsTargetsDefinition.Name:
			if f := handler.ListTargets; f != nil {
				t, err := f(ctx)
				if err != nil {
					return nil, false, err
				}
				if t == nil {
					return nil, true, nil
				}
				res, err := t.ToResult()
				return res, true, err
			}
		case lint.SubrequestLintDefinition.Name:
			if f := handler.Lint; f != nil {
				warnings, err := f(ctx)
				if err != nil {
					return nil, false, err
				}
				if warnings == nil {
					return nil, true, nil
				}
				res, err := warnings.ToResult(nil)
				return res, true, err
			}
		default:
			if custom, ok := handler.Custom[req]; ok && custom.Handle != nil {
				res, err := custom.Handle(ctx)
				return res, true, err
			}
			return nil, false, errors.Errorf("unknown request %q", req)
		}
	}

	if handler.Build == nil {
		return nil, false, errors.New("no build handler configured")
	}
	res, err = handler.Build(ctx)
	return res, false, err
}

func describe(h RequestHandler) (*gwclient.Result, error) {
	all := []subrequests.Request{}
	if h.Outline != nil {
		all = append(all, outline.SubrequestsOutlineDefinition)
	}
	if h.ListTargets != nil {
		all = append(all, targets.SubrequestsTargetsDefinition)
	}
	if h.Lint != nil {
		all = append(all, lint.SubrequestLintDefinition)
	}
	for _, custom := range h.Custom {
		if custom.Definition.Name != "" {
			all = append(all, custom.Definition)
		}
	}
	all = append(all, subrequests.SubrequestsDescribeDefinition)

	dt, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return nil, err
	}

	b := bytes.NewBuffer(nil)
	if err := subrequests.PrintDescribe(dt, b); err != nil {
		return nil, err
	}

	res := gwclient.NewResult()
	res.Metadata = map[string][]byte{
		"result.json": dt,
		"result.txt":  b.Bytes(),
		"version":     []byte(subrequests.SubrequestsDescribeDefinition.Version),
	}
	return res, nil
}
