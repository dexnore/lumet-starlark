package buildkit

import (
	buildkitclient "github.com/dexnore/lumet-starlark/starlark/buildkit/client"
	gatewaygen "github.com/dexnore/lumet-starlark/starlark/gen/gateway"
	"github.com/dexnore/lumet-starlark/starlarkrt"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// Module exposes BuildKit submodules (client and gateway) to Starlark.
var Module = &starlarkstruct.Module{
	Name:    "buildkit",
	Members: starlark.StringDict{},
}

func init() {
	starlarkrt.AttachSubmodule(Module.Members, "client", buildkitclient.Module)
	starlarkrt.AttachSubmodule(Module.Members, "gateway", gatewaygen.Module)
}
