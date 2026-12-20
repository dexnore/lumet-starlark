package starlarkrt

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net"
	"reflect"
	"strings"
	"time"

	"github.com/containerd/platforms"
	ocispecs "github.com/opencontainers/image-spec/specs-go/v1"
	startime "go.starlark.net/lib/time"
	"go.starlark.net/starlark"
)

var (
	contextType  = reflect.TypeFor[context.Context]()
	timeType     = reflect.TypeFor[time.Time]()
	netIPType    = reflect.TypeFor[net.IP]()
	readerType   = reflect.TypeFor[io.Reader]()
	platformType = reflect.TypeFor[ocispecs.Platform]()
	anyType      = reflect.TypeFor[any]()
	errorType    = reflect.TypeFor[error]()
)

// StageResolver resolves a Starlark stage value (e.g. *instructions.State,
// llb.State, or []instructions.Instruction) into a value assignable to
// targetType (typically *llb.State).
type StageResolver func(thread *starlark.Thread, v starlark.Value, targetType reflect.Type) (reflect.Value, bool, error)

var stageResolvers []StageResolver

// RegisterStageResolver registers a hook used by dict unpacking when a
// non-string value is passed to a "from" field on a struct that also has
// "from_state".
func RegisterStageResolver(fn StageResolver) {
	if fn != nil {
		stageResolvers = append(stageResolvers, fn)
	}
}

func resolveStageRef(thread *starlark.Thread, v starlark.Value, targetType reflect.Type) (reflect.Value, bool, error) {
	for _, fn := range stageResolvers {
		rv, handled, err := fn(thread, v, targetType)
		if err != nil {
			return reflect.Value{}, true, err
		}
		if handled {
			return rv, true, nil
		}
	}
	return reflect.Value{}, false, nil
}

// UnpackAs converts a Starlark value into Go type T.
func UnpackAs[T any](thread *starlark.Thread, v starlark.Value) (T, error) {
	var zero T
	targetType := reflect.TypeFor[T]()
	rv, err := UnpackType(thread, v, targetType)
	if err != nil {
		return zero, err
	}
	if !rv.IsValid() {
		return zero, nil
	}
	return rv.Interface().(T), nil
}

// UnpackVariadic unpacks remaining positional arguments or an optional keyword list into []T.
func UnpackVariadic[T any](thread *starlark.Thread, kwVal starlark.Value, rest starlark.Tuple) ([]T, error) {
	if kwVal != nil && len(rest) > 0 {
		return nil, fmt.Errorf("got both positional and keyword variadic arguments")
	}
	if kwVal != nil {
		return UnpackAs[[]T](thread, kwVal)
	}
	if len(rest) == 0 {
		return nil, nil
	}
	out := make([]T, len(rest))
	for i, item := range rest {
		v, err := UnpackAs[T](thread, item)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i, err)
		}
		out[i] = v
	}
	return out, nil
}

// SplitVariadicArgs splits positional args at fixedCount.
func SplitVariadicArgs(args starlark.Tuple, fixedCount int) (starlark.Tuple, starlark.Tuple, error) {
	if len(args) <= fixedCount {
		return args, nil, nil
	}
	return args[:fixedCount], args[fixedCount:], nil
}

// ConsumeContextArg optionally consumes a leading context.Context (or None, or ctx=... kwarg)
// and otherwise defaults to ContextFromThread(thread).
func ConsumeContextArg(thread *starlark.Thread, args starlark.Tuple, kwargs []starlark.Tuple, paramName string) (starlark.Tuple, []starlark.Tuple, context.Context, error) {
	for i, kv := range kwargs {
		if string(kv[0].(starlark.String)) == paramName {
			ctx, err := UnpackAs[context.Context](thread, kv[1])
			if err != nil {
				return nil, nil, nil, err
			}
			filtered := make([]starlark.Tuple, 0, len(kwargs)-1)
			filtered = append(filtered, kwargs[:i]...)
			filtered = append(filtered, kwargs[i+1:]...)
			return args, filtered, ctx, nil
		}
	}
	if len(args) > 0 {
		if _, isNone := args[0].(starlark.NoneType); isNone {
			return args[1:], kwargs, ContextFromThread(thread), nil
		}
		if w, ok := args[0].(Wrapper); ok {
			if ctx, ok := w.GoValue().(context.Context); ok {
				return args[1:], kwargs, ctx, nil
			}
		}
	}
	return args, kwargs, ContextFromThread(thread), nil
}

// UnpackType converts a Starlark value into a reflect.Value of targetType.
func UnpackType(thread *starlark.Thread, v starlark.Value, targetType reflect.Type) (reflect.Value, error) {
	if v == nil || v == starlark.None {
		switch targetType.Kind() {
		case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
			if targetType == contextType {
				return reflect.ValueOf(ContextFromThread(thread)), nil
			}
			return reflect.Zero(targetType), nil
		default:
			return reflect.Value{}, fmt.Errorf("got None, want %s", targetType)
		}
	}

	if targetType == anyType {
		val := ToGo(v)
		if val == nil {
			return reflect.Zero(targetType), nil
		}
		return reflect.ValueOf(val), nil
	}

	if w, ok := v.(Wrapper); ok {
		if rv, matched := unwrapCompatible(w.GoValue(), targetType); matched {
			return rv, nil
		}
	}

	if rv, handled, err := unpackSpecialType(thread, v, targetType); handled {
		return rv, err
	}

	if targetType.Kind() == reflect.Ptr {
		elemVal, err := UnpackType(thread, v, targetType.Elem())
		if err != nil {
			return reflect.Value{}, err
		}
		ptr := reflect.New(targetType.Elem())
		ptr.Elem().Set(elemVal)
		return ptr, nil
	}

	return unpackByKind(thread, v, targetType)
}

func unwrapCompatible(gv any, targetType reflect.Type) (reflect.Value, bool) {
	if gv == nil {
		return reflect.Value{}, false
	}
	rv := reflect.ValueOf(gv)
	if rv.Type() == targetType {
		return rv, true
	}
	if targetType.Kind() == reflect.Interface && rv.Kind() == reflect.Ptr && !rv.IsNil() && rv.Elem().Type().AssignableTo(targetType) {
		return rv.Elem(), true
	}
	if rv.Type().AssignableTo(targetType) {
		if targetType.Kind() != reflect.Interface {
			return rv.Convert(targetType), true
		}
		return rv, true
	}
	if rv.Kind() == reflect.Ptr && !rv.IsNil() && rv.Elem().Type().AssignableTo(targetType) {
		elem := rv.Elem()
		if targetType.Kind() != reflect.Interface && elem.Type() != targetType {
			return elem.Convert(targetType), true
		}
		return elem, true
	}
	if targetType.Kind() == reflect.Ptr && rv.Type().AssignableTo(targetType.Elem()) {
		val := rv
		if val.Type() != targetType.Elem() {
			val = val.Convert(targetType.Elem())
		}
		ptr := reflect.New(targetType.Elem())
		ptr.Elem().Set(val)
		return ptr, true
	}
	if rv.Kind() == reflect.Func && targetType.Kind() == reflect.Func && rv.Type().ConvertibleTo(targetType) {
		return rv.Convert(targetType), true
	}
	return reflect.Value{}, false
}

func unpackSpecialType(thread *starlark.Thread, v starlark.Value, targetType reflect.Type) (reflect.Value, bool, error) {
	switch targetType {
	case contextType:
		return reflect.Value{}, true, fmt.Errorf("got %s, want context.Context", v.Type())
	case timeType:
		switch x := v.(type) {
		case startime.Time:
			return reflect.ValueOf(time.Time(x)), true, nil
		case starlark.String:
			t, err := time.Parse(time.RFC3339, string(x))
			if err != nil {
				return reflect.Value{}, true, fmt.Errorf("invalid time %q: %w", string(x), err)
			}
			return reflect.ValueOf(t), true, nil
		}
		return reflect.Value{}, true, fmt.Errorf("got %s, want time.Time", v.Type())
	case netIPType:
		switch x := v.(type) {
		case starlark.String:
			ip := net.ParseIP(string(x))
			if ip == nil {
				return reflect.Value{}, true, fmt.Errorf("invalid IP address %q", string(x))
			}
			return reflect.ValueOf(ip), true, nil
		case starlark.Bytes:
			return reflect.ValueOf(net.IP([]byte(x))), true, nil
		}
		return reflect.Value{}, true, fmt.Errorf("got %s, want net.IP", v.Type())
	case readerType:
		switch x := v.(type) {
		case starlark.String:
			return reflect.ValueOf(io.Reader(strings.NewReader(string(x)))), true, nil
		case starlark.Bytes:
			return reflect.ValueOf(io.Reader(bytes.NewReader([]byte(x)))), true, nil
		}
		return reflect.Value{}, true, fmt.Errorf("got %s, want io.Reader", v.Type())
	case platformType:
		if s, ok := starlark.AsString(v); ok {
			p, err := platforms.Parse(s)
			if err != nil {
				return reflect.Value{}, true, err
			}
			return reflect.ValueOf(p), true, nil
		}
	}
	return reflect.Value{}, false, nil
}

func unpackByKind(thread *starlark.Thread, v starlark.Value, targetType reflect.Type) (reflect.Value, error) {
	switch targetType.Kind() {
	case reflect.Bool:
		b, ok := v.(starlark.Bool)
		if !ok {
			return reflect.Value{}, fmt.Errorf("got %s, want bool", v.Type())
		}
		out := reflect.New(targetType).Elem()
		out.SetBool(bool(b))
		return out, nil

	case reflect.String:
		s, ok := starlark.AsString(v)
		if !ok {
			return reflect.Value{}, fmt.Errorf("got %s, want string", v.Type())
		}
		out := reflect.New(targetType).Elem()
		out.SetString(s)
		return out, nil

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := starlark.NumberToInt(v)
		if err != nil {
			return reflect.Value{}, fmt.Errorf("got %s, want int: %w", v.Type(), err)
		}
		i, ok := n.Int64()
		if !ok || reflect.Zero(targetType).OverflowInt(i) {
			return reflect.Value{}, fmt.Errorf("int %v overflows %s", v, targetType)
		}
		out := reflect.New(targetType).Elem()
		out.SetInt(i)
		return out, nil

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		n, err := starlark.NumberToInt(v)
		if err != nil {
			return reflect.Value{}, fmt.Errorf("got %s, want int: %w", v.Type(), err)
		}
		u, ok := n.Uint64()
		if !ok || reflect.Zero(targetType).OverflowUint(u) {
			return reflect.Value{}, fmt.Errorf("int %v overflows %s", v, targetType)
		}
		out := reflect.New(targetType).Elem()
		out.SetUint(u)
		return out, nil

	case reflect.Float32, reflect.Float64:
		f, ok := starlark.AsFloat(v)
		if !ok || math.IsNaN(f) && targetType.Kind() == reflect.Float32 {
			return reflect.Value{}, fmt.Errorf("got %s, want float", v.Type())
		}
		out := reflect.New(targetType).Elem()
		out.SetFloat(f)
		return out, nil

	case reflect.Slice:
		return unpackSlice(thread, v, targetType)

	case reflect.Map:
		return unpackMap(thread, v, targetType)

	case reflect.Struct:
		return unpackStruct(thread, v, targetType)

	case reflect.Func:
		if c, ok := v.(starlark.Callable); ok {
			return makeCallableFunc(thread, c, targetType), nil
		}
		return reflect.Value{}, fmt.Errorf("got %s, want %s", v.Type(), targetType)

	default:
		return reflect.Value{}, fmt.Errorf("got %s, want %s", v.Type(), targetType)
	}
}

func unpackSlice(thread *starlark.Thread, v starlark.Value, targetType reflect.Type) (reflect.Value, error) {
	if targetType.Elem().Kind() == reflect.Uint8 {
		switch x := v.(type) {
		case starlark.Bytes:
			out := reflect.MakeSlice(targetType, len(x), len(x))
			reflect.Copy(out, reflect.ValueOf([]byte(x)))
			return out, nil
		case starlark.String:
			b := []byte(x)
			out := reflect.MakeSlice(targetType, len(b), len(b))
			reflect.Copy(out, reflect.ValueOf(b))
			return out, nil
		}
	}

	if _, isStr := v.(starlark.String); isStr {
		return reflect.Value{}, fmt.Errorf("got string, want %s", targetType)
	}
	if _, isBytes := v.(starlark.Bytes); isBytes {
		return reflect.Value{}, fmt.Errorf("got bytes, want %s", targetType)
	}
	if _, isMap := v.(starlark.Mapping); isMap {
		return reflect.Value{}, fmt.Errorf("got %s, want %s", v.Type(), targetType)
	}

	it, ok := v.(starlark.Iterable)
	if !ok {
		return reflect.Value{}, fmt.Errorf("got %s, want iterable for %s", v.Type(), targetType)
	}
	iter := it.Iterate()
	defer iter.Done()

	out := reflect.MakeSlice(targetType, 0, 0)
	var elem starlark.Value
	for iter.Next(&elem) {
		ev, err := UnpackType(thread, elem, targetType.Elem())
		if err != nil {
			return reflect.Value{}, err
		}
		out = reflect.Append(out, ev)
	}
	return out, nil
}

func unpackMap(thread *starlark.Thread, v starlark.Value, targetType reflect.Type) (reflect.Value, error) {
	m, ok := v.(starlark.IterableMapping)
	if !ok {
		return reflect.Value{}, fmt.Errorf("got %s, want dict for %s", v.Type(), targetType)
	}
	items := m.Items()
	out := reflect.MakeMapWithSize(targetType, len(items))
	for _, item := range items {
		kv, err := UnpackType(thread, item[0], targetType.Key())
		if err != nil {
			return reflect.Value{}, err
		}
		vv, err := UnpackType(thread, item[1], targetType.Elem())
		if err != nil {
			return reflect.Value{}, err
		}
		out.SetMapIndex(kv, vv)
	}
	return out, nil
}

func unpackStruct(thread *starlark.Thread, v starlark.Value, targetType reflect.Type) (reflect.Value, error) {
	out := reflect.New(targetType).Elem()
	fields := exportedFieldIndices(targetType)

	switch x := v.(type) {
	case starlark.IterableMapping:
		for _, item := range x.Items() {
			k, ok := starlark.AsString(item[0])
			if !ok {
				return reflect.Value{}, fmt.Errorf("struct dict key must be string, got %s", item[0].Type())
			}
			if (k == "from" || k == "from_") {
				if _, isStr := starlark.AsString(item[1]); !isStr {
					if stateIdx, hasState := fields["from_state"]; hasState {
						stateField := out.FieldByIndex(stateIdx)
						if rv, handled, err := resolveStageRef(thread, item[1], stateField.Type()); handled {
							if err != nil {
								return reflect.Value{}, fmt.Errorf("%s.%s: %w", targetType, k, err)
							}
							stateField.Set(rv)
							continue
						}
						fv, err := UnpackType(thread, item[1], stateField.Type())
						if err != nil {
							return reflect.Value{}, fmt.Errorf("%s.%s: %w", targetType, k, err)
						}
						stateField.Set(fv)
						continue
					}
				}
			}
			idx, ok := fields[k]
			if !ok {
				idx, ok = fields[k+"_"]
			}
			if !ok {
				return reflect.Value{}, fmt.Errorf("%s has no field %q", targetType, k)
			}
			fv, err := UnpackType(thread, item[1], out.FieldByIndex(idx).Type())
			if err != nil {
				return reflect.Value{}, fmt.Errorf("%s.%s: %w", targetType, k, err)
			}
			out.FieldByIndex(idx).Set(fv)
		}
		return out, nil

	case starlark.HasAttrs:
		for _, name := range x.AttrNames() {
			idx, ok := fields[name]
			if !ok {
				continue
			}
			attrVal, err := x.Attr(name)
			if err != nil {
				return reflect.Value{}, err
			}
			fv, err := UnpackType(thread, attrVal, out.FieldByIndex(idx).Type())
			if err != nil {
				return reflect.Value{}, fmt.Errorf("%s.%s: %w", targetType, name, err)
			}
			out.FieldByIndex(idx).Set(fv)
		}
		return out, nil

	default:
		return reflect.Value{}, fmt.Errorf("got %s, want %s", v.Type(), targetType)
	}
}

func makeCallableFunc(parent *starlark.Thread, fn starlark.Callable, funcType reflect.Type) reflect.Value {
	var parentPrint func(*starlark.Thread, string)
	var parentLoad func(*starlark.Thread, string) (starlark.StringDict, error)
	var parentCtx context.Context
	if parent != nil {
		parentPrint = parent.Print
		parentLoad = parent.Load
		parentCtx = ContextFromThread(parent)
	}

	return reflect.MakeFunc(funcType, func(in []reflect.Value) []reflect.Value {
		t := &starlark.Thread{
			Name:  "callback:" + fn.Name(),
			Print: parentPrint,
			Load:  parentLoad,
		}
		ThreadWithContext(t, parentCtx)

		sArgs := make(starlark.Tuple, 0, len(in))
		for _, arg := range in {
			if arg.Type() == contextType && arg.IsValid() && !arg.IsNil() {
				ThreadWithContext(t, arg.Interface().(context.Context))
			}
			sArgs = append(sArgs, FromGo(arg.Interface()))
		}

		res, err := starlark.Call(t, fn, sArgs, nil)
		// Retry without leading context argument if the Starlark callable omitted it.
		if err != nil && len(in) > 0 && in[0].Type() == contextType {
			res2, err2 := starlark.Call(t, fn, sArgs[1:], nil)
			if err2 == nil {
				res, err = res2, nil
			}
		}

		return unpackFuncResults(t, funcType, res, err)
	})
}

func unpackFuncResults(thread *starlark.Thread, funcType reflect.Type, res starlark.Value, callErr error) []reflect.Value {
	numOut := funcType.NumOut()
	out := make([]reflect.Value, numOut)
	for i := range numOut {
		out[i] = reflect.Zero(funcType.Out(i))
	}

	hasErr := numOut > 0 && funcType.Out(numOut-1) == errorType
	if callErr != nil {
		if hasErr {
			out[numOut-1] = reflect.ValueOf(callErr)
			return out
		}
		panic(callErr)
	}

	nonErrCount := numOut
	if hasErr {
		nonErrCount--
	}

	switch nonErrCount {
	case 0:
		return out
	case 1:
		v, err := UnpackType(thread, res, funcType.Out(0))
		if err != nil {
			if hasErr {
				out[numOut-1] = reflect.ValueOf(err)
				return out
			}
			panic(err)
		}
		out[0] = v
		return out
	default:
		tup, ok := res.(starlark.Tuple)
		if !ok || len(tup) != nonErrCount {
			err := fmt.Errorf("expected %d-tuple return value, got %s", nonErrCount, res.Type())
			if hasErr {
				out[numOut-1] = reflect.ValueOf(err)
				return out
			}
			panic(err)
		}
		for i := range nonErrCount {
			v, err := UnpackType(thread, tup[i], funcType.Out(i))
			if err != nil {
				if hasErr {
					out[numOut-1] = reflect.ValueOf(err)
					return out
				}
				panic(err)
			}
			out[i] = v
		}
		return out
	}
}
