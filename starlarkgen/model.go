package starlarkgen

import (
	"cmp"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

// ImportSpec describes a Go import line in generated output.
type ImportSpec struct {
	Alias string
	Path  string
}

// SubmoduleModel describes a direct child subpackage attached to a parent module.
type SubmoduleModel struct {
	Alias        string
	ImportPath   string
	StarlarkName string
}

// PackageModel holds all extracted declarations for one Go package.
type PackageModel struct {
	CommandLine        string
	DestPkg            string
	ModuleName         string
	SrcImportPath      string
	SrcPkgAlias        string
	Imports            []ImportSpec
	Submodules         []SubmoduleModel
	Consts             []ConstModel
	Vars               []VarModel
	Funcs              []CallModel
	UnexportedSigFuncs []UnexportedSigFuncModel
	Structs            []StructModel
	DefinedTypes       []DefinedTypeModel
	Interfaces         []InterfaceModel
	Aliases            []AliasModel
}

// ConstModel describes an exported package constant.
type ConstModel struct {
	GoName       string
	StarlarkName string
	Expr         string
}

// VarModel describes an exported package variable.
type VarModel struct {
	GoName       string
	StarlarkName string
}

// ParamModel describes one Go function or method parameter.
type ParamModel struct {
	VarName      string
	StarlarkName string
	TypeStr      string
	ElemTypeStr  string
	IsOptional   bool
	OptionFields []FieldModel
}

// ResultModel describes one Go function or method return value.
type ResultModel struct {
	VarName       string
	TypeStr       string
	IsError       bool
	IsInstruction bool
}

// CallModel describes a Go function or method signature and body generation details.
type CallModel struct {
	GoName            string
	StarlarkName      string
	WrapperName       string
	HasContext        bool
	ContextParamName  string
	FixedParams       []ParamModel
	VariadicParam     *ParamModel
	Results           []ResultModel
	HasError          bool
	NonErrResultCount int
}

// UnexportedSigFuncModel describes an exported function whose signature
// references an unexported type (e.g. func Readonly(m *mount)).
type UnexportedSigFuncModel struct {
	GoName       string
	StarlarkName string
}

// FieldModel describes an exported (direct or promoted) struct field.
type FieldModel struct {
	GoName       string
	StarlarkName string
	VarName      string
	TypeStr      string
}

// StructModel describes an exported Go struct type.
type StructModel struct {
	GoName        string
	StarlarkName  string
	WrapperName   string
	CtorName      string
	QualifiedType string
	Fields        []FieldModel
	Methods       []CallModel
	HasStringer   bool
}

// DefinedTypeModel describes an exported defined non-struct, non-interface type.
type DefinedTypeModel struct {
	GoName                  string
	StarlarkName            string
	WrapperName             string
	CtorName                string
	QualifiedType           string
	UnderlyingTypeStr       string
	UnderlyingHasUnexported bool
	IsCallable              bool
	IsOrdered               bool
	IsString                bool
	IsBool                  bool
	Methods                 []CallModel
}

// InterfaceMethodModel describes one method of a Go interface.
type InterfaceMethodModel struct {
	GoName       string
	StarlarkName string
	ParamList    string
	ResultList   string
	ArgNames     []string
	ResultTypes  []string
	HasError     bool
	NonErrCount  int
	HasContext   bool
	Call         CallModel
}

// InterfaceModel describes an exported Go interface type.
type InterfaceModel struct {
	GoName               string
	StarlarkName         string
	WrapperName          string
	ImplName             string
	CtorName             string
	QualifiedType        string
	HasUnexportedMethods bool
	Methods              []InterfaceMethodModel
}

// AliasModel describes an exported Go type alias (type A = B).
type AliasModel struct {
	GoName        string
	StarlarkName  string
	QualifiedType string
}

// importManager assigns deterministic, collision-free import aliases.
type importManager struct {
	srcImportPath string
	destPkg       string
	usedAliases   map[string]string // alias -> importPath
	pathToAlias   map[string]string // importPath -> alias
}

func newImportManager(srcImportPath, destPkg string) *importManager {
	m := &importManager{
		srcImportPath: srcImportPath,
		destPkg:       destPkg,
		usedAliases:   map[string]string{},
		pathToAlias:   map[string]string{},
	}
	// Reserve standard runtime aliases.
	m.reserve("starlark", "go.starlark.net/starlark")
	m.reserve("starlarkstruct", "go.starlark.net/starlarkstruct")
	m.reserve("starlarkrt", "github.com/dexnore/lumet-starlark/starlarkrt")
	m.reserve("fmt", "fmt")
	m.reserve("targetpkg", srcImportPath)
	return m
}

func (m *importManager) reserve(alias, pkgPath string) {
	m.usedAliases[alias] = pkgPath
	m.pathToAlias[pkgPath] = alias
}

func (m *importManager) qualifier(pkg *types.Package) string {
	if pkg == nil {
		return ""
	}
	p := pkg.Path()
	if alias, ok := m.pathToAlias[p]; ok {
		return alias
	}
	base := pkg.Name()
	if base == "" {
		base = path.Base(p)
	}
	base = sanitizeIdent(base)
	alias := base
	for i := 1; ; i++ {
		if existing, used := m.usedAliases[alias]; !used || existing == p {
			m.usedAliases[alias] = p
			m.pathToAlias[p] = alias
			return alias
		}
		alias = base + "_" + itoa(i)
	}
}

func (m *importManager) specs(extra ...string) []ImportSpec {
	paths := map[string]bool{
		"fmt":                          true,
		"go.starlark.net/starlark":     true,
		"go.starlark.net/starlarkstruct": true,
		"github.com/dexnore/lumet-starlark/starlarkrt": true,
		m.srcImportPath:                true,
	}
	for _, p := range extra {
		if p != "" {
			paths[p] = true
		}
	}
	for p := range m.pathToAlias {
		paths[p] = true
	}

	out := make([]ImportSpec, 0, len(paths))
	for p := range maps.Keys(paths) {
		alias := m.pathToAlias[p]
		defaultName := path.Base(p)
		if alias == defaultName {
			alias = ""
		}
		out = append(out, ImportSpec{Alias: alias, Path: p})
	}
	slices.SortFunc(out, func(a, b ImportSpec) int {
		return cmp.Compare(a.Path, b.Path)
	})
	return out
}

func sanitizeIdent(s string) string {
	var b strings.Builder
	for i, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "pkg"
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
