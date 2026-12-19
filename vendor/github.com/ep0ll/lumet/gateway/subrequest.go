package gateway

import (
	"bytes"
	"context"
	"encoding/json"

	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"github.com/moby/buildkit/frontend/subrequests"
	"github.com/moby/buildkit/frontend/subrequests/convertllb"
	lint "github.com/moby/buildkit/frontend/subrequests/lint"
	outline "github.com/moby/buildkit/frontend/subrequests/outline"
	targets "github.com/moby/buildkit/frontend/subrequests/targets"
	"github.com/moby/buildkit/solver/errdefs"
)

type subrequest struct {
	def subrequests.Request
	run func(ctx context.Context) (*gwclient.Result, error)
}

func addSubrequest[T any](
	all []subrequest,
	def subrequests.Request,
	fn func(context.Context) (*T, error),
	toResult func(*T) (*gwclient.Result, error),
) []subrequest {
	if fn == nil {
		return all
	}
	return append(all, subrequest{def, func(ctx context.Context) (*gwclient.Result, error) {
		v, err := fn(ctx)
		if err != nil || v == nil {
			return nil, err
		}
		return toResult(v)
	}})
}

// subrequests lists the subrequests h implements. It is the single source of
// truth for both dispatching and the "describe" answer, so the two can never
// disagree (the old describe() forgot lint).
func (h RequestHandler) subrequests() []subrequest {
	var all []subrequest
	all = addSubrequest(all, outline.SubrequestsOutlineDefinition, h.Outline, (*outline.Outline).ToResult)
	all = addSubrequest(all, targets.SubrequestsTargetsDefinition, h.ListTargets, (*targets.List).ToResult)
	all = addSubrequest(all, lint.SubrequestLintDefinition, h.Lint, func(l *lint.LintResults) (*gwclient.Result, error) {
		return l.ToResult(nil)
	})
	all = addSubrequest(all, convertllb.SubrequestConvertLLBDefinition, h.ConvertLLB, (*convertllb.Result).ToResult)
	return all
}

// runSubrequest executes the subrequest called name. handled=false with a nil
// error means AllowOther is true and the request should fall through to Build.
func (h RequestHandler) runSubrequest(ctx context.Context, name string) (*gwclient.Result, bool, error) {
	all := h.subrequests()
	if name == subrequests.RequestSubrequestsDescribe {
		res, err := describe(all)
		return res, true, err
	}
	for _, s := range all {
		if s.def.Name == name {
			res, err := s.run(ctx)
			return res, true, err
		}
	}
	if h.AllowOther {
		return nil, false, nil
	}
	// A known subrequest this frontend does not implement must not fall
	// through to a full build.
	return nil, true, errdefs.NewUnsupportedSubrequestError(name)
}

func describe(all []subrequest) (*gwclient.Result, error) {
	defs := make([]subrequests.Request, 0, len(all)+1)
	for _, s := range all {
		defs = append(defs, s.def)
	}
	defs = append(defs, subrequests.SubrequestsDescribeDefinition)

	dt, err := json.MarshalIndent(defs, "", "  ")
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
