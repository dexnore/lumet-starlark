// Package subrequests provides BuildKit subrequest adapters (outline, targets,
// convertllb, and lint) for decoupled instructions.State values.
package subrequests

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/dexnore/lumet/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/linter"
	"github.com/moby/buildkit/frontend/subrequests/convertllb"
	"github.com/moby/buildkit/frontend/subrequests/lint"
	"github.com/moby/buildkit/frontend/subrequests/outline"
	"github.com/moby/buildkit/frontend/subrequests/targets"
	"github.com/moby/buildkit/solver/pb"
	digest "github.com/opencontainers/go-digest"
)

// Outline builds a BuildKit outline.Outline from s's declared StageArgs,
// Secrets, and SSH sockets.
func Outline(s *instructions.State) *outline.Outline {
	o := &outline.Outline{}

	for _, a := range s.StageArgs {
		arg := outline.Arg{
			Name: a.Key,
		}
		if a.Value != nil {
			arg.Value = *a.Value
		}
		o.Args = append(o.Args, arg)
	}

	secretIDs := slices.Collect(maps.Keys(s.Secrets))
	slices.Sort(secretIDs)
	for _, id := range secretIDs {
		info := s.Secrets[id]
		o.Secrets = append(o.Secrets, outline.Secret{
			Name:     id,
			Required: info.Required,
		})
	}

	sshIDs := slices.Collect(maps.Keys(s.SSH))
	slices.Sort(sshIDs)
	for _, id := range sshIDs {
		info := s.SSH[id]
		o.SSH = append(o.SSH, outline.SSH{
			Name:     id,
			Required: info.Required,
		})
	}

	return o
}

// ConvertLLB marshals s.LLB into a BuildKit convertllb.Result.
func ConvertLLB(ctx context.Context, s *instructions.State) (*convertllb.Result, error) {
	def, err := s.LLB.Marshal(ctx)
	if err != nil {
		return nil, err
	}
	res := &convertllb.Result{
		Def:      make(map[digest.Digest]*pb.Op, len(def.Def)),
		Metadata: def.Metadata,
		Source:   def.Source,
	}
	for _, dt := range def.Def {
		var op pb.Op
		if err := op.UnmarshalVT(dt); err != nil {
			return nil, err
		}
		res.Def[digest.FromBytes(dt)] = &op
	}
	return res, nil
}

// ListTargets returns a BuildKit targets.List of all named stages in s.
func ListTargets(s *instructions.State) *targets.List {
	list := &targets.List{}
	names := slices.Collect(maps.Keys(s.Stages))
	slices.Sort(names)
	for _, name := range names {
		list.Targets = append(list.Targets, targets.Target{
			Name:    name,
			Default: strings.EqualFold(name, s.StageName),
		})
	}
	return list
}

// Lint runs BuildKit linter checks (e.g. secret-in-ARG/ENV) against s and
// returns lint.LintResults.
func Lint(s *instructions.State) *lint.LintResults {
	results := &lint.LintResults{}
	for _, a := range s.StageArgs {
		if looksLikeSecretKey(a.Key) {
			r := linter.RuleSecretsUsedInArgOrEnv
			results.AddWarning(r.Name, r.Description, r.URL, r.Format("ARG", a.Key), 0, nil)
		}
	}
	for _, envStr := range s.Image.Config.Env {
		k, _, _ := strings.Cut(envStr, "=")
		if looksLikeSecretKey(k) {
			r := linter.RuleSecretsUsedInArgOrEnv
			results.AddWarning(r.Name, r.Description, r.URL, r.Format("ENV", k), 0, nil)
		}
	}
	return results
}

func looksLikeSecretKey(k string) bool {
	upper := strings.ToUpper(k)
	for _, token := range []string{"SECRET", "PASSWORD", "PASSWD", "TOKEN", "API_KEY", "APIKEY", "PRIVATE_KEY"} {
		if strings.Contains(upper, token) {
			return true
		}
	}
	return false
}
