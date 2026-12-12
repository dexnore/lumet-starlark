module github.com/ep0ll/lumet-starlark

go 1.27

require (
	github.com/ep0ll/lumet v0.0.0-20261212114452-7552a45dc0f7
	github.com/moby/buildkit v0.35.1
	go.starlark.net v0.0.0-20261204002516-d911e04ae551
	golang.org/x/tools v0.51.0
)

// Use the exact BuildKit source revision pinned by the lumet-golang submodule.
replace github.com/moby/buildkit => ./third_party/lumet-golang/third_party/buildkit
