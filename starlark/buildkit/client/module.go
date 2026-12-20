package client

import (
	llbgen "github.com/ep0ll/lumet-starlark/starlark/gen/llb"
	"github.com/ep0ll/lumet-starlark/starlarkrt"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// Module exposes BuildKit client submodules to Starlark.
var Module = &starlarkstruct.Module{
	Name:    "client",
	Members: starlark.StringDict{},
}

func init() {
	starlarkrt.AttachSubmodule(Module.Members, "llb", llbgen.Module)
}
