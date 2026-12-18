package starlarkrt

import (
	"context"
	"fmt"
	"hash/fnv"
	"maps"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/stoewer/go-strcase"
	startime "go.starlark.net/lib/time"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// Wrapper is implemented by generated and external Go value wrappers exposed to Starlark.
type Wrapper interface {
	starlark.Value
	GoValue() any
}

const contextLocalKey = "starlarkrt.context"

// ThreadWithContext attaches ctx to thread for functions accepting context.Context.
func ThreadWithContext(thread *starlark.Thread, ctx context.Context) {
	if thread != nil && ctx != nil {
		thread.SetLocal(contextLocalKey, ctx)
	}
}

// ContextFromThread returns the context attached to thread, or context.Background().
func ContextFromThread(thread *starlark.Thread) context.Context {
	if thread != nil {
		if ctx, ok := thread.Local(contextLocalKey).(context.Context); ok && ctx != nil {
			return ctx
		}
	}
	return context.Background()
}

// CallSiteHook can transform a Go value using the Starlark builtin's caller
// frame. It returns handled=false when the value is not relevant to the hook.
type CallSiteHook func(thread *starlark.Thread, value any) (transformed any, handled bool)

var (
	callSiteHooksMu sync.RWMutex
	callSiteHooks   []CallSiteHook
)

// RegisterCallSiteHook registers a value transformer invoked by FromGoAt.
// Hooks should be registered during package initialization and must be safe for
// concurrent Starlark evaluations.
func RegisterCallSiteHook(hook CallSiteHook) {
	if hook == nil {
		return
	}
	callSiteHooksMu.Lock()
	callSiteHooks = append(callSiteHooks, hook)
	callSiteHooksMu.Unlock()
}

// FromGoAt converts a Go value to Starlark after applying registered
// call-site-aware transformations. The caller frame is still available here,
// while the generated builtin is executing on the Starlark thread.
func FromGoAt(thread *starlark.Thread, value any) starlark.Value {
	if thread != nil && value != nil {
		callSiteHooksMu.RLock()
		hooks := slices.Clone(callSiteHooks)
		callSiteHooksMu.RUnlock()
		for _, hook := range hooks {
			if transformed, handled := hook(thread, value); handled {
				value = transformed
			}
		}
	}
	return FromGo(value)
}

// CallerPosition returns the current Starlark caller's source position.
// Depth zero is the generated Go builtin itself; depth one is the Starlark
// frame that invoked it.
func CallerPosition(thread *starlark.Thread) (syntax.Position, bool) {
	if thread == nil || thread.CallStackDepth() < 2 {
		return syntax.Position{}, false
	}
	pos := thread.CallFrame(1).Pos
	return pos, pos.IsValid() && pos.Line > 0
}

var (
	registryMu sync.RWMutex
	registry   = map[reflect.Type]func(any) starlark.Value{}
)

// RegisterStruct registers a Starlark wrapper constructor for struct type T (accepting *T).
func RegisterStruct[T any](fn func(*T) starlark.Value) {
	t := reflect.TypeFor[T]()
	pt := reflect.TypeFor[*T]()

	registryMu.Lock()
	defer registryMu.Unlock()

	registry[pt] = func(v any) starlark.Value {
		p, _ := v.(*T)
		if p == nil {
			return starlark.None
		}
		return fn(p)
	}
	registry[t] = func(v any) starlark.Value {
		val, _ := v.(T)
		p := new(T)
		*p = val
		return fn(p)
	}
}

// RegisterValue registers a Starlark wrapper constructor for a non-struct type T.
func RegisterValue[T any](fn func(T) starlark.Value) {
	t := reflect.TypeFor[T]()
	pt := reflect.TypeFor[*T]()

	registryMu.Lock()
	defer registryMu.Unlock()

	registry[t] = func(v any) starlark.Value {
		if v == nil {
			return starlark.None
		}
		val, ok := v.(T)
		if !ok {
			return starlark.None
		}
		return fn(val)
	}
	registry[pt] = func(v any) starlark.Value {
		p, _ := v.(*T)
		if p == nil {
			return starlark.None
		}
		return fn(*p)
	}
}

func lookupRegistered(t reflect.Type) (func(any) starlark.Value, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	fn, ok := registry[t]
	return fn, ok
}

// FromGo converts an arbitrary Go value into its Starlark representation.
func FromGo(v any) starlark.Value {
	if v == nil {
		return starlark.None
	}
	if sv, ok := v.(starlark.Value); ok {
		return sv
	}

	rv := reflect.ValueOf(v)
	if isNilReflect(rv) {
		return starlark.None
	}

	if fn, ok := lookupRegistered(rv.Type()); ok {
		return fn(v)
	}

	if t, ok := v.(time.Time); ok {
		return startime.Time(t)
	}
	if tp, ok := v.(*time.Time); ok {
		return startime.Time(*tp)
	}

	switch rv.Kind() {
	case reflect.Bool:
		return starlark.Bool(rv.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if rv.Type().PkgPath() == "" {
			return starlark.MakeInt64(rv.Int())
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if rv.Type().PkgPath() == "" {
			return starlark.MakeUint64(rv.Uint())
		}
	case reflect.Float32, reflect.Float64:
		if rv.Type().PkgPath() == "" {
			return starlark.Float(rv.Float())
		}
	case reflect.String:
		if rv.Type().PkgPath() == "" {
			return starlark.String(rv.String())
		}
	case reflect.Slice:
		if rv.Type().Elem().Kind() == reflect.Uint8 && rv.Type().PkgPath() == "" {
			return starlark.Bytes(rv.Bytes())
		}
		elems := make([]starlark.Value, rv.Len())
		for i := range rv.Len() {
			elems[i] = FromGo(rv.Index(i).Interface())
		}
		return starlark.NewList(elems)
	case reflect.Array:
		elems := make([]starlark.Value, rv.Len())
		for i := range rv.Len() {
			elems[i] = FromGo(rv.Index(i).Interface())
		}
		return starlark.NewList(elems)
	case reflect.Map:
		d := starlark.NewDict(rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			k := FromGo(iter.Key().Interface())
			val := FromGo(iter.Value().Interface())
			_ = d.SetKey(k, val)
		}
		return d
	case reflect.Ptr:
		if rv.Elem().Type().PkgPath() == "" && rv.Elem().Kind() != reflect.Struct {
			return FromGo(rv.Elem().Interface())
		}
	}

	return NewExternal(v)
}

// ToGo converts a Starlark value into an idiomatic Go value for `any` parameters.
func ToGo(v starlark.Value) any {
	if v == nil {
		return nil
	}
	if w, ok := v.(Wrapper); ok {
		return w.GoValue()
	}
	switch x := v.(type) {
	case starlark.NoneType:
		return nil
	case starlark.Bool:
		return bool(x)
	case starlark.Int:
		if i, ok := x.Int64(); ok {
			return i
		}
		if u, ok := x.Uint64(); ok {
			return u
		}
		return x.BigInt()
	case starlark.Float:
		return float64(x)
	case starlark.String:
		return string(x)
	case starlark.Bytes:
		return []byte(x)
	case startime.Time:
		return time.Time(x)
	case *starlark.List:
		out := make([]any, x.Len())
		for i := range x.Len() {
			out[i] = ToGo(x.Index(i))
		}
		return out
	case starlark.Tuple:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = ToGo(item)
		}
		return out
	case *starlark.Dict:
		out := make(map[any]any, x.Len())
		for _, item := range x.Items() {
			out[ToGo(item[0])] = ToGo(item[1])
		}
		return out
	case starlark.HasAttrs:
		out := make(map[string]any)
		for _, name := range x.AttrNames() {
			val, err := x.Attr(name)
			if err == nil && val != nil {
				out[name] = ToGo(val)
			}
		}
		return out
	default:
		return v
	}
}

// SortedAttrNames merges, sorts, and deduplicates attribute name lists.
func SortedAttrNames(lists ...[]string) []string {
	var all []string
	for _, l := range lists {
		all = append(all, l...)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// HashAny computes a stable FNV-1a hash for pointer/string values.
func HashAny(v any) (uint32, error) {
	if v == nil {
		return 0, nil
	}
	rv := reflect.ValueOf(v)
	h := fnv.New32a()
	switch rv.Kind() {
	case reflect.Ptr, reflect.UnsafePointer, reflect.Chan, reflect.Map, reflect.Func:
		_, _ = fmt.Fprintf(h, "%T:%x", v, rv.Pointer())
		return h.Sum32(), nil
	case reflect.String:
		return starlark.String(rv.String()).Hash()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return starlark.MakeInt64(rv.Int()).Hash()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return starlark.MakeUint64(rv.Uint()).Hash()
	case reflect.Bool:
		return starlark.Bool(rv.Bool()).Hash()
	default:
		if rv.Type().Comparable() {
			_, _ = fmt.Fprintf(h, "%T:%v", v, v)
			return h.Sum32(), nil
		}
		return 0, fmt.Errorf("unhashable type: %s", rv.Type())
	}
}

// StarlarkKeywords contains all reserved keywords in Starlark-Go syntax.
var starlarkKeywords = map[string]bool{
	"and":      true,
	"as":       true,
	"async":    true,
	"await":    true,
	"break":    true,
	"class":    true,
	"continue": true,
	"def":      true,
	"del":      true,
	"elif":     true,
	"else":     true,
	"except":   true,
	"finally":  true,
	"for":      true,
	"from":     true,
	"global":   true,
	"if":       true,
	"import":   true,
	"in":       true,
	"is":       true,
	"lambda":   true,
	"load":     true,
	"nonlocal": true,
	"not":      true,
	"or":       true,
	"pass":     true,
	"raise":    true,
	"return":   true,
	"try":      true,
	"while":    true,
	"with":     true,
	"yield":    true,
}

// StarlarkName converts a Go identifier into a Starlark snake_case identifier,
// escaping reserved Starlark keywords with a trailing underscore.
func StarlarkName(goName string) string {
	s := strcase.SnakeCase(goName)
	if starlarkKeywords[s] {
		return s + "_"
	}
	return s
}

// Keywords returns a cloned set of reserved Starlark keywords.
func Keywords() map[string]bool {
	return maps.Clone(starlarkKeywords)
}

func isNilReflect(rv reflect.Value) bool {
	if !rv.IsValid() {
		return true
	}
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		return rv.IsNil()
	default:
		return false
	}
}
