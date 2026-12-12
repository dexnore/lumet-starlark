package starlarkrt

import (
	"context"
	"fmt"
	"reflect"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// ExternalValue wraps an arbitrary Go value (primarily external package structs,
// enums, or functions) so Starlark scripts can inspect fields, call methods,
// and pass it back to Go.
type ExternalValue struct {
	val    reflect.Value
	frozen bool
}

var (
	_ Wrapper              = (*ExternalValue)(nil)
	_ starlark.HasAttrs    = (*ExternalValue)(nil)
	_ starlark.HasSetField = (*ExternalValue)(nil)
	_ starlark.Comparable  = (*ExternalValue)(nil)
	_ starlark.Callable    = (*ExternalValue)(nil)
)

// NewExternal wraps v in an ExternalValue.
func NewExternal(v any) *ExternalValue {
	if v == nil {
		return &ExternalValue{}
	}
	return &ExternalValue{val: reflect.ValueOf(v)}
}

func (e *ExternalValue) GoValue() any {
	if !e.val.IsValid() {
		return nil
	}
	return e.val.Interface()
}

func (e *ExternalValue) String() string {
	if !e.val.IsValid() || isNilReflect(e.val) {
		return fmt.Sprintf("<nil %s>", e.Type())
	}
	if s, ok := e.val.Interface().(fmt.Stringer); ok {
		return s.String()
	}
	return fmt.Sprintf("<%s %v>", e.Type(), e.val.Interface())
}

func (e *ExternalValue) Type() string {
	if !e.val.IsValid() {
		return "nil"
	}
	return e.val.Type().String()
}

func (e *ExternalValue) Freeze() {
	e.frozen = true
}

func (e *ExternalValue) Truth() starlark.Bool {
	if !e.val.IsValid() || isNilReflect(e.val) {
		return false
	}
	return starlark.Bool(!e.val.IsZero())
}

func (e *ExternalValue) Hash() (uint32, error) {
	return HashAny(e.GoValue())
}

func (e *ExternalValue) Name() string {
	return e.Type()
}

func (e *ExternalValue) CallInternal(thread *starlark.Thread, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if !e.val.IsValid() || e.val.Kind() != reflect.Func {
		return nil, fmt.Errorf("unhandled call on non-function %s", e.Type())
	}
	return CallReflectFunc(thread, e.Type(), e.val, args, kwargs)
}

func (e *ExternalValue) CompareSameType(op syntax.Token, yVal starlark.Value, _ int) (bool, error) {
	y, ok := yVal.(*ExternalValue)
	if !ok {
		return false, nil
	}
	switch op {
	case syntax.EQL:
		if !e.val.IsValid() || !y.val.IsValid() {
			return !e.val.IsValid() && !y.val.IsValid(), nil
		}
		if e.val.Type().Comparable() && y.val.Type().Comparable() && e.val.Type() == y.val.Type() {
			return e.val.Interface() == y.val.Interface(), nil
		}
		return false, nil
	case syntax.NEQ:
		eq, err := e.CompareSameType(syntax.EQL, yVal, 0)
		return !eq, err
	default:
		return false, fmt.Errorf("%s %s %s not implemented", e.Type(), op, y.Type())
	}
}

func (e *ExternalValue) Attr(name string) (starlark.Value, error) {
	if !e.val.IsValid() || isNilReflect(e.val) {
		return nil, starlark.NoSuchAttrError(fmt.Sprintf("%s has no .%s attribute", e.Type(), name))
	}

	if sv := e.structValue(); sv.IsValid() {
		fields := exportedFieldIndices(sv.Type())
		if idx, ok := fields[name]; ok {
			return FromGo(sv.FieldByIndex(idx).Interface()), nil
		}
	}

	methods := exportedMethodMap(e.val)
	if m, ok := methods[name]; ok {
		return starlark.NewBuiltin(name, func(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
			return CallReflectFunc(thread, name, m, args, kwargs)
		}), nil
	}

	return nil, starlark.NoSuchAttrError(fmt.Sprintf("%s has no .%s attribute", e.Type(), name))
}

func (e *ExternalValue) AttrNames() []string {
	if !e.val.IsValid() || isNilReflect(e.val) {
		return nil
	}
	var names []string
	if sv := e.structValue(); sv.IsValid() {
		for k := range exportedFieldIndices(sv.Type()) {
			names = append(names, k)
		}
	}
	for k := range exportedMethodMap(e.val) {
		names = append(names, k)
	}
	return SortedAttrNames(names)
}

func (e *ExternalValue) SetField(name string, val starlark.Value) error {
	if e.frozen {
		return fmt.Errorf("cannot assign to field %q of frozen %s", name, e.Type())
	}
	sv := e.structValue()
	if !sv.IsValid() {
		return starlark.NoSuchAttrError(fmt.Sprintf("%s has no assignable field .%s", e.Type(), name))
	}
	fields := exportedFieldIndices(sv.Type())
	idx, ok := fields[name]
	if !ok {
		return starlark.NoSuchAttrError(fmt.Sprintf("%s has no .%s field", e.Type(), name))
	}
	f := sv.FieldByIndex(idx)
	if !f.CanSet() {
		return fmt.Errorf("%s.%s is immutable", e.Type(), name)
	}
	unpacked, err := UnpackType(nil, val, f.Type())
	if err != nil {
		return fmt.Errorf("setting %s.%s: %w", e.Type(), name, err)
	}
	f.Set(unpacked)
	return nil
}

func (e *ExternalValue) structValue() reflect.Value {
	rv := e.val
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return reflect.Value{}
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return reflect.Value{}
	}
	return rv
}

// CallReflectFunc invokes a Go reflect.Value function/method from Starlark.
func CallReflectFunc(thread *starlark.Thread, name string, fn reflect.Value, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	ft := fn.Type()
	numIn := ft.NumIn()
	isVariadic := ft.IsVariadic()

	var ctxArg context.Context
	hasLeadingCtx := numIn > 0 && ft.In(0) == contextType
	if hasLeadingCtx {
		var err error
		args, kwargs, ctxArg, err = ConsumeContextArg(thread, args, kwargs, "ctx")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}

	if len(kwargs) > 0 {
		return nil, fmt.Errorf("%s: unexpected keyword arguments", name)
	}

	callArgs := make([]reflect.Value, 0, len(args)+1)
	if hasLeadingCtx {
		callArgs = append(callArgs, reflect.ValueOf(ctxArg))
	}

	expectedFixed := numIn
	if hasLeadingCtx {
		expectedFixed--
	}
	if isVariadic {
		expectedFixed--
	}

	if !isVariadic && len(args) != expectedFixed {
		return nil, fmt.Errorf("%s: got %d arguments, want %d", name, len(args), expectedFixed)
	}
	if isVariadic && len(args) < expectedFixed {
		return nil, fmt.Errorf("%s: got %d arguments, want at least %d", name, len(args), expectedFixed)
	}

	offset := 0
	if hasLeadingCtx {
		offset = 1
	}

	for i := range expectedFixed {
		rv, err := UnpackType(thread, args[i], ft.In(offset+i))
		if err != nil {
			return nil, fmt.Errorf("%s: parameter %d: %w", name, i, err)
		}
		callArgs = append(callArgs, rv)
	}
	if isVariadic {
		elemType := ft.In(numIn - 1).Elem()
		for i := expectedFixed; i < len(args); i++ {
			rv, err := UnpackType(thread, args[i], elemType)
			if err != nil {
				return nil, fmt.Errorf("%s: parameter %d: %w", name, i, err)
			}
			callArgs = append(callArgs, rv)
		}
	}

	return PackResults(fn.Call(callArgs))
}

// PackResults converts Go function return values into a Starlark Value and error.
func PackResults(results []reflect.Value) (starlark.Value, error) {
	if len(results) == 0 {
		return starlark.None, nil
	}
	if last := results[len(results)-1]; last.Type() == errorType {
		if !last.IsNil() {
			return nil, last.Interface().(error)
		}
		results = results[:len(results)-1]
	}
	switch len(results) {
	case 0:
		return starlark.None, nil
	case 1:
		return FromGo(results[0].Interface()), nil
	default:
		tup := make(starlark.Tuple, len(results))
		for i, r := range results {
			tup[i] = FromGo(r.Interface())
		}
		return tup, nil
	}
}

func exportedFieldIndices(t reflect.Type) map[string][]int {
	out := map[string][]int{}
	var walk func(typ reflect.Type, prefix []int)
	walk = func(typ reflect.Type, prefix []int) {
		for i := range typ.NumField() {
			f := typ.Field(i)
			idx := append(append([]int(nil), prefix...), i)
			if f.IsExported() {
				name := StarlarkName(f.Name)
				if _, exists := out[name]; !exists {
					out[name] = idx
				}
			}
			if f.Anonymous {
				ft := f.Type
				if ft.Kind() == reflect.Ptr {
					ft = ft.Elem()
				}
				if ft.Kind() == reflect.Struct {
					walk(ft, idx)
				}
			}
		}
	}
	walk(t, nil)
	return out
}

func exportedMethodMap(rv reflect.Value) map[string]reflect.Value {
	t := rv.Type()
	out := make(map[string]reflect.Value, t.NumMethod())
	for i := range t.NumMethod() {
		m := t.Method(i)
		if m.IsExported() {
			out[StarlarkName(m.Name)] = rv.Method(i)
		}
	}
	return out
}
