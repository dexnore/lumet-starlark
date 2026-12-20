package gateway

import (
	gatewayclient "github.com/ep0ll/lumet-starlark/starlark/gen/gateway/client"
	"github.com/ep0ll/lumet-starlark/starlarkrt"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// Module exposes BuildKit gateway submodules to Starlark.
var Module = &starlarkstruct.Module{
	Name:    "gateway",
	Members: starlark.StringDict{},
}

func init() {
	starlarkrt.AttachSubmodule(Module.Members, "client", gatewayclient.Module)
}
