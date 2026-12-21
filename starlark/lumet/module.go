package lumet

import (
	contextgen "github.com/dexnore/lumet-starlark/starlark/gen/context"
	instructionsgen "github.com/dexnore/lumet-starlark/starlark/gen/instructions"
	"github.com/dexnore/lumet-starlark/starlarkrt"
	"github.com/moby/buildkit/client/llb/imagemetaresolver"
	"github.com/moby/buildkit/client/llb/sourceresolver"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// Module exposes the active BuildKit gateway client, derived resolvers, and
// Lumet submodules (context, instructions) to Starlark scripts via the
// predeclared `lumet` module.
var Module = &starlarkstruct.Module{
	Name: "lumet",
	Members: starlark.StringDict{
		"client":              starlark.NewBuiltin("client", fnClient),
		"image_meta_resolver": starlark.NewBuiltin("image_meta_resolver", fnImageMetaResolver),
		"source_resolver":     starlark.NewBuiltin("source_resolver", fnSourceResolver),
	},
}

func init() {
	starlarkrt.AttachSubmodule(Module.Members, "context", contextgen.Module)
	starlarkrt.AttachSubmodule(Module.Members, "instructions", instructionsgen.Module)
}

func fnClient(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 0); err != nil {
		return nil, err
	}
	c := starlarkrt.GatewayClientFromThread(thread)
	if c == nil {
		return starlark.None, nil
	}
	return starlarkrt.FromGo(c), nil
}

func fnImageMetaResolver(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 0); err != nil {
		return nil, err
	}
	if c := starlarkrt.GatewayClientFromThread(thread); c != nil {
		return starlarkrt.FromGo(sourceresolver.NewImageMetaResolver(c)), nil
	}
	return starlarkrt.FromGo(imagemetaresolver.Default()), nil
}

func fnSourceResolver(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 0); err != nil {
		return nil, err
	}
	c := starlarkrt.GatewayClientFromThread(thread)
	if c == nil {
		return starlark.None, nil
	}
	return starlarkrt.FromGo(c), nil
}
