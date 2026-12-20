package starlarkrt

import (
	"fmt"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// CallableModule wraps a Starlark callable together with a module so the same
// attribute name can be both invoked (e.g. instructions.run(...)) and accessed
// as a submodule (e.g. instructions.run.exec(...)).
type CallableModule struct {
	fn  starlark.Callable
	mod *starlarkstruct.Module
}

var (
	_ starlark.Value    = (*CallableModule)(nil)
	_ starlark.Callable = (*CallableModule)(nil)
	_ starlark.HasAttrs = (*CallableModule)(nil)
)

// NewCallableModule returns a Starlark value that delegates calls to fn and
// attribute lookups to mod.
func NewCallableModule(fn starlark.Callable, mod *starlarkstruct.Module) *CallableModule {
	return &CallableModule{fn: fn, mod: mod}
}

// AttachSubmodule exposes sub under members[name]. If members[name] already
// holds a callable, it is wrapped in a CallableModule so both call syntax and
// submodule attribute access continue to work.
func AttachSubmodule(members starlark.StringDict, name string, sub *starlarkstruct.Module) {
	if existing, exists := members[name]; exists {
		if fn, ok := existing.(starlark.Callable); ok {
			members[name] = NewCallableModule(fn, sub)
		}
		return
	}
	members[name] = sub
}

func (m *CallableModule) Name() string {
	return m.fn.Name()
}

func (m *CallableModule) CallInternal(thread *starlark.Thread, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	// Call directly rather than via starlark.Call so the caller frame depth
	// stays unchanged for callsite source-map hooks.
	return m.fn.CallInternal(thread, args, kwargs)
}

func (m *CallableModule) Attr(name string) (starlark.Value, error) {
	return m.mod.Attr(name)
}

func (m *CallableModule) AttrNames() []string {
	return m.mod.AttrNames()
}

func (m *CallableModule) Freeze() {
	m.fn.Freeze()
	m.mod.Freeze()
}

func (m *CallableModule) Hash() (uint32, error) {
	return 0, fmt.Errorf("unhashable: %s", m.Type())
}

func (m *CallableModule) String() string {
	return fmt.Sprintf("<module %q>", m.mod.Name)
}

func (m *CallableModule) Truth() starlark.Bool {
	return true
}

func (m *CallableModule) Type() string {
	return m.mod.Type()
}
