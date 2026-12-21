package gateway

import (
	gatewayclient "github.com/dexnore/lumet-starlark/starlark/gen/gateway/client"
	"github.com/dexnore/lumet-starlark/starlarkrt"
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
