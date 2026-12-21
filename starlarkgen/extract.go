package starlarkgen

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/format"
	"go/types"
	"io"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/dexnore/lumet-starlark/starlarkrt"
	"golang.org/x/tools/go/packages"
)

// Extractor generates Starlark-Go bindings from Go packages using text/template.
type Extractor struct {
	Dest        string   // Destination Go package name (defaults to source package name).
	ModuleName  string   // Starlark module name (defaults to snake_case of Dest).
	CommandLine string   // Generator attribution string for file header.
	Include     []string // Optional regexp filters of exported symbols to include.
	Exclude     []string // Optional regexp filters of exported symbols to exclude.
}

// ExtractPackage generates Starlark-Go bindings for pkg and writes formatted Go source to w.
func (e *Extractor) ExtractPackage(pkg *packages.Package, w io.Writer) error {
	if pkg == nil || pkg.Types == nil {
		return fmt.Errorf("package has no type information")
	}
	return e.ExtractTypesPackage(pkg.Types, w)
}

// ExtractTypesPackage generates Starlark-Go bindings for a *types.Package and writes to w.
func (e *Extractor) ExtractTypesPackage(tp *types.Package, w io.Writer) error {
	sc := tp.Scope()
	names := slices.Clone(sc.Names())
	slices.Sort(names)
	objs := make([]types.Object, 0, len(names))
	for _, name := range names {
		if obj := sc.Lookup(name); obj != nil {
			objs = append(objs, obj)
		}
	}
	model, err := e.buildModel(tp, objs, true)
	if err != nil {
		return err
	}
	src, err := renderTemplate(packageTemplate, model)
	if err != nil {
		return err
	}
	_, err = w.Write(src)
	return err
}

// ExtractFile generates Starlark-Go bindings for a single AST file in pkg.
func (e *Extractor) ExtractFile(pkg *packages.Package, file *ast.File, w io.Writer) error {
	if pkg == nil || pkg.Types == nil || pkg.TypesInfo == nil {
		return fmt.Errorf("package has no type information")
	}
	objs := collectFileObjects(pkg.TypesInfo, file)
	model, err := e.buildModel(pkg.Types, objs, false)
	if err != nil {
		return err
	}
	src, err := renderTemplate(fileTemplate, model)
	if err != nil {
		return err
	}
	_, err = w.Write(src)
	return err
}

// ExtractModuleFile generates the shared Module declaration file for a multi-file package.
func (e *Extractor) ExtractModuleFile(tp *types.Package, w io.Writer) error {
	dest := e.Dest
	if dest == "" {
		dest = tp.Name()
	}
	modName := e.ModuleName
	if modName == "" {
		modName = starlarkrt.StarlarkName(tp.Name())
	}
	cmdLine := e.CommandLine
	if cmdLine == "" {
		cmdLine = "starlarkgen " + tp.Path()
	}
	model := &PackageModel{
		CommandLine:   cmdLine,
		DestPkg:       dest,
		ModuleName:    modName,
		SrcImportPath: tp.Path(),
	}
	src, err := renderTemplate(moduleTemplate, model)
	if err != nil {
		return err
	}
	_, err = w.Write(src)
	return err
}

// ExtractInitFile generates the post-registration init file for a multi-file package.
func (e *Extractor) ExtractInitFile(tp *types.Package, w io.Writer) error {
	return e.ExtractInitFileWithSubmodules(tp, nil, w)
}

// ExtractInitFileWithSubmodules generates the post-registration init file for a
// multi-file package, optionally attaching direct child subpackages as submodules.
func (e *Extractor) ExtractInitFileWithSubmodules(tp *types.Package, submodules []SubmoduleModel, w io.Writer) error {
	dest := e.Dest
	if dest == "" {
		dest = tp.Name()
	}
	cmdLine := e.CommandLine
	if cmdLine == "" {
		cmdLine = "starlarkgen " + tp.Path()
	}
	model := &PackageModel{
		CommandLine: cmdLine,
		DestPkg:     dest,
		Submodules:  submodules,
	}
	src, err := renderTemplate(initTemplate, model)
	if err != nil {
		return err
	}
	_, err = w.Write(src)
	return err
}

func collectFileObjects(info *types.Info, file *ast.File) []types.Object {
	var objs []types.Object
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name != nil {
				if obj := info.Defs[d.Name]; obj != nil {
					objs = append(objs, obj)
				}
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.ValueSpec:
					for _, ident := range s.Names {
						if obj := info.Defs[ident]; obj != nil {
							objs = append(objs, obj)
						}
					}
				case *ast.TypeSpec:
					if obj := info.Defs[s.Name]; obj != nil {
						objs = append(objs, obj)
					}
				}
			}
		}
	}
	return objs
}

func (e *Extractor) buildModel(tp *types.Package, objs []types.Object, singleFile bool) (*PackageModel, error) {
	dest := e.Dest
	if dest == "" {
		dest = tp.Name()
	}
	modName := e.ModuleName
	if modName == "" {
		modName = starlarkrt.StarlarkName(tp.Name())
	}
	cmdLine := e.CommandLine
	if cmdLine == "" {
		cmdLine = "starlarkgen " + tp.Path()
	}

	im := newImportManager(tp.Path(), dest)
	model := &PackageModel{
		CommandLine:   cmdLine,
		DestPkg:       dest,
		ModuleName:    modName,
		SrcImportPath: tp.Path(),
		SrcPkgAlias:   im.qualifier(tp),
	}

	needContext := false
	needSyntax := false

	for _, obj := range objs {
		if obj == nil || !obj.Exported() {
			continue
		}
		name := obj.Name()
		ok, err := e.shouldInclude(name)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}

		switch o := obj.(type) {
		case *types.Const:
			model.Consts = append(model.Consts, e.buildConst(o, tp, im))

		case *types.Var:
			model.Vars = append(model.Vars, VarModel{
				GoName:       o.Name(),
				StarlarkName: starlarkrt.StarlarkName(o.Name()),
			})

		case *types.Func:
			sig := o.Type().(*types.Signature)
			if sig.TypeParams().Len() > 0 || sig.RecvTypeParams().Len() > 0 {
				continue
			}
			if signatureHasUnexported(sig, tp) {
				model.UnexportedSigFuncs = append(model.UnexportedSigFuncs, UnexportedSigFuncModel{
					GoName:       o.Name(),
					StarlarkName: starlarkrt.StarlarkName(o.Name()),
				})
				continue
			}
			call := buildCallModel(o.Name(), "fn_"+o.Name(), sig, im)
			if tp.Path() == "github.com/dexnore/lumet/instructions" && isInstructionDecorator(o.Name()) {
				for i := range call.Results {
					call.Results[i].IsInstruction = false
				}
			}
			if call.HasContext {
				needContext = true
			}
			model.Funcs = append(model.Funcs, call)

		case *types.TypeName:
			if o.IsAlias() {
				unaliased := types.Unalias(o.Type())
				if t, ok := unaliased.(*types.Named); ok && t.TypeParams().Len() > 0 {
					continue
				}
				if a, ok := o.Type().(*types.Alias); ok && a.TypeParams().Len() > 0 {
					continue
				}
				if hasUnexportedType(unaliased, tp) {
					continue
				}
				model.Aliases = append(model.Aliases, AliasModel{
					GoName:        o.Name(),
					StarlarkName:  starlarkrt.StarlarkName(o.Name()),
					QualifiedType: types.TypeString(unaliased, im.qualifier),
				})
				continue
			}
			named, ok := o.Type().(*types.Named)
			if !ok || named.TypeParams().Len() > 0 {
				continue
			}

			switch under := named.Underlying().(type) {
			case *types.Struct:
				needSyntax = true
				sm := buildStructModel(o, named, under, tp, im)
				for _, m := range sm.Methods {
					if m.HasContext {
						needContext = true
					}
				}
				model.Structs = append(model.Structs, sm)

			case *types.Interface:
				if under.NumMethods() == 0 && under.NumEmbeddeds() != 0 {
					// Generic constraint interface.
					continue
				}
				needSyntax = true
				imdl := buildInterfaceModel(o, named, under, tp, im)
				for _, m := range imdl.Methods {
					if m.HasContext || m.Call.HasContext {
						needContext = true
					}
				}
				model.Interfaces = append(model.Interfaces, imdl)

			default:
				dm := buildDefinedTypeModel(o, named, under, tp, im)
				if dm.IsOrdered || dm.IsString || dm.IsBool {
					needSyntax = true
				}
				for _, m := range dm.Methods {
					if m.HasContext {
						needContext = true
					}
				}
				model.DefinedTypes = append(model.DefinedTypes, dm)
			}
		}
	}

	var extra []string
	if needContext {
		extra = append(extra, "context")
	}
	if needSyntax {
		extra = append(extra, "go.starlark.net/syntax")
	}
	// Ensure context and syntax are only listed in Imports when actually referenced.
	hasDecls := len(model.Consts)+len(model.Vars)+len(model.Funcs)+len(model.UnexportedSigFuncs)+
		len(model.Structs)+len(model.DefinedTypes)+len(model.Interfaces)+len(model.Aliases) > 0
	if hasDecls {
		constsOnly := len(model.Consts) > 0 &&
			len(model.Vars)+len(model.Funcs)+len(model.UnexportedSigFuncs)+
				len(model.Structs)+len(model.DefinedTypes)+len(model.Interfaces)+len(model.Aliases) == 0
		model.Imports = filterUsedImports(im.specs(extra...), needContext, needSyntax, singleFile, constsOnly)
	}
	return model, nil
}

func filterUsedImports(specs []ImportSpec, needContext, needSyntax, singleFile, constsOnly bool) []ImportSpec {
	return slices.DeleteFunc(specs, func(s ImportSpec) bool {
		switch s.Path {
		case "fmt", "github.com/dexnore/lumet-starlark/starlarkrt":
			return constsOnly
		case "context":
			return !needContext
		case "go.starlark.net/syntax":
			return !needSyntax
		case "go.starlark.net/starlarkstruct":
			return !singleFile
		default:
			return false
		}
	})
}

func (e *Extractor) shouldInclude(name string) (bool, error) {
	if len(e.Include) > 0 {
		matched, err := matchAny(name, e.Include)
		if err != nil || !matched {
			return false, err
		}
	}
	excluded, err := matchAny(name, e.Exclude)
	if err != nil {
		return false, err
	}
	return !excluded, nil
}

func matchAny(name string, patterns []string) (bool, error) {
	for _, pat := range patterns {
		ok, err := regexp.MatchString(pat, name)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

func (e *Extractor) buildConst(o *types.Const, tp *types.Package, im *importManager) ConstModel {
	name := o.Name()
	qual := im.qualifier(tp) + "." + name
	expr := fmt.Sprintf("starlarkrt.FromGo(%s)", qual)

	if b, ok := o.Type().(*types.Basic); ok && (b.Info()&types.IsUntyped) != 0 {
		switch o.Val().Kind() {
		case constant.Bool:
			expr = fmt.Sprintf("starlark.Bool(%s)", qual)
		case constant.String:
			expr = fmt.Sprintf("starlark.String(%s)", qual)
		case constant.Int:
			if v, exact := constant.Int64Val(o.Val()); exact {
				expr = fmt.Sprintf("starlark.MakeInt64(%d)", v)
			} else if v, exact := constant.Uint64Val(o.Val()); exact {
				expr = fmt.Sprintf("starlark.MakeUint64(%d)", v)
			}
		case constant.Float:
			f, _ := constant.Float64Val(o.Val())
			expr = fmt.Sprintf("starlark.Float(%g)", f)
		}
	} else if named, ok := o.Type().(*types.Named); ok && named.Obj().Pkg() == tp {
		expr = fmt.Sprintf("newWrap_%s(%s)", named.Obj().Name(), qual)
	}

	return ConstModel{
		GoName:       name,
		StarlarkName: starlarkrt.StarlarkName(name),
		Expr:         expr,
	}
}

func buildCallModel(goName, wrapperName string, sig *types.Signature, im *importManager) CallModel {
	cm := CallModel{
		GoName:       goName,
		StarlarkName: starlarkrt.StarlarkName(goName),
		WrapperName:  wrapperName,
	}

	params := sig.Params()
	startIdx := 0
	if params.Len() > 0 && isContextType(params.At(0).Type()) {
		cm.HasContext = true
		pName := params.At(0).Name()
		if pName == "" {
			pName = "ctx"
		}
		cm.ContextParamName = starlarkrt.StarlarkName(pName)
		startIdx = 1
	}

	usedParamStarlarkNames := map[string]int{}
	for i := startIdx; i < params.Len(); i++ {
		p := params.At(i)
		rawName := p.Name()
		if rawName == "" {
			rawName = fmt.Sprintf("a%d", i)
		}
		sName := starlarkrt.StarlarkName(rawName)
		if count := usedParamStarlarkNames[sName]; count > 0 {
			sName = fmt.Sprintf("%s_%d", sName, count)
		}
		usedParamStarlarkNames[sName]++

		isVariadic := sig.Variadic() && i == params.Len()-1
		if isVariadic {
			sl := p.Type().(*types.Slice)
			cm.VariadicParam = &ParamModel{
				VarName:      fmt.Sprintf("p%d", i),
				StarlarkName: sName,
				TypeStr:      types.TypeString(p.Type(), im.qualifier),
				ElemTypeStr:  types.TypeString(sl.Elem(), im.qualifier),
			}
		} else {
			cm.FixedParams = append(cm.FixedParams, ParamModel{
				VarName:      fmt.Sprintf("p%d", i),
				StarlarkName: sName,
				TypeStr:      types.TypeString(p.Type(), im.qualifier),
			})
		}
	}

	if cm.VariadicParam == nil && len(cm.FixedParams) > 0 && params.Len() > 0 {
		lastType := params.At(params.Len() - 1).Type()
		if st, isStruct := lastType.Underlying().(*types.Struct); isStruct {
			last := &cm.FixedParams[len(cm.FixedParams)-1]
			last.IsOptional = true
			for i := range st.NumFields() {
				f := st.Field(i)
				if !f.Exported() {
					continue
				}
				fStarlark := starlarkrt.StarlarkName(f.Name())
				if usedParamStarlarkNames[fStarlark] > 0 {
					continue
				}
				usedParamStarlarkNames[fStarlark]++
				last.OptionFields = append(last.OptionFields, FieldModel{
					GoName:       f.Name(),
					StarlarkName: fStarlark,
					VarName:      fmt.Sprintf("opt_%d", i),
					TypeStr:      types.TypeString(f.Type(), im.qualifier),
				})
			}
		}
	}

	results := sig.Results()
	for i := range results.Len() {
		r := results.At(i)
		isErr := i == results.Len()-1 && isErrorType(r.Type())
		varName := fmt.Sprintf("r%d", i)
		if isErr {
			varName = "err"
			cm.HasError = true
		} else {
			cm.NonErrResultCount++
		}
		cm.Results = append(cm.Results, ResultModel{
			VarName: varName,
			IsError:       isErr,
			IsInstruction: isInstructionResult(r.Type()),
		})
	}

	return cm
}


func isInstructionDecorator(name string) bool {
	return name == "WithConstraints" || name == "WithLocation"
}

func isInstructionResult(t types.Type) bool {
	t = types.Unalias(t)
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Name() == "Instruction" &&
		obj.Pkg() != nil &&
		obj.Pkg().Path() == "github.com/dexnore/lumet/instructions"
}

func buildStructModel(obj *types.TypeName, named *types.Named, st *types.Struct, tp *types.Package, im *importManager) StructModel {
	name := obj.Name()
	sm := StructModel{
		GoName:        name,
		StarlarkName:  starlarkrt.StarlarkName(name),
		WrapperName:   "Wrap_" + name,
		CtorName:      "ctor_" + name,
		QualifiedType: types.TypeString(named, im.qualifier),
		Fields:        collectStructFields(st, tp, im),
		Methods:       collectMethods(named, name, tp, im),
		HasStringer:   implementsStringer(named),
	}
	return sm
}

func collectStructFields(st *types.Struct, tp *types.Package, im *importManager) []FieldModel {
	type queueItem struct {
		st *types.Struct
	}
	seen := map[string]bool{}
	visitedStructs := map[*types.Struct]bool{}
	var fields []FieldModel

	// Breadth-first traversal respects Go field promotion shadowing rules (shallowest wins).
	queue := []queueItem{{st: st}}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if visitedStructs[curr.st] {
			continue
		}
		visitedStructs[curr.st] = true

		for i := range curr.st.NumFields() {
			f := curr.st.Field(i)
			if f.Exported() && !hasUnexportedType(f.Type(), tp) {
				sName := starlarkrt.StarlarkName(f.Name())
				if !seen[sName] {
					seen[sName] = true
					fields = append(fields, FieldModel{
						GoName:       f.Name(),
						StarlarkName: sName,
						VarName:      fmt.Sprintf("f%d", len(fields)),
						TypeStr:      types.TypeString(f.Type(), im.qualifier),
					})
				}
			}
			if f.Embedded() {
				ft := f.Type()
				if ptr, ok := ft.(*types.Pointer); ok {
					// Skip pointer embeddings when nil dereference could occur at runtime unless direct.
					_ = ptr
					continue
				}
				if embSt, ok := ft.Underlying().(*types.Struct); ok {
					queue = append(queue, queueItem{st: embSt})
				}
			}
		}
	}
	return fields
}

func collectMethods(named *types.Named, typeName string, tp *types.Package, im *importManager) []CallModel {
	mset := types.NewMethodSet(types.NewPointer(named))
	var methods []CallModel
	for i := range mset.Len() {
		sel := mset.At(i)
		fn, ok := sel.Obj().(*types.Func)
		if !ok || !fn.Exported() {
			continue
		}
		sig := fn.Type().(*types.Signature)
		if sig.TypeParams().Len() > 0 || sig.RecvTypeParams().Len() > 0 {
			continue
		}
		if signatureHasUnexported(sig, tp) {
			continue
		}
		methods = append(methods, buildCallModel(fn.Name(), "m_"+typeName+"_"+fn.Name(), sig, im))
	}
	slices.SortFunc(methods, func(a, b CallModel) int {
		return cmp.Compare(a.StarlarkName, b.StarlarkName)
	})
	return methods
}

func buildDefinedTypeModel(obj *types.TypeName, named *types.Named, under types.Type, tp *types.Package, im *importManager) DefinedTypeModel {
	name := obj.Name()
	dm := DefinedTypeModel{
		GoName:                  name,
		StarlarkName:            starlarkrt.StarlarkName(name),
		WrapperName:             "Wrap_" + name,
		CtorName:                "ctor_" + name,
		QualifiedType:           types.TypeString(named, im.qualifier),
		UnderlyingHasUnexported: hasUnexportedType(under, tp),
		Methods:                 collectMethods(named, name, tp, im),
	}
	if !dm.UnderlyingHasUnexported && dm.IsCallable {
		dm.UnderlyingTypeStr = types.TypeString(under, im.qualifier)
	}
	if _, ok := under.(*types.Signature); ok {
		dm.IsCallable = true
	}
	if b, ok := under.(*types.Basic); ok {
		info := b.Info()
		switch {
		case (info & (types.IsInteger | types.IsFloat)) != 0:
			dm.IsOrdered = true
		case (info & types.IsString) != 0:
			dm.IsOrdered = true
			dm.IsString = true
		case (info & types.IsBoolean) != 0:
			dm.IsBool = true
		}
	}
	return dm
}

func buildInterfaceModel(obj *types.TypeName, named *types.Named, iface *types.Interface, tp *types.Package, im *importManager) InterfaceModel {
	name := obj.Name()
	imdl := InterfaceModel{
		GoName:        name,
		StarlarkName:  starlarkrt.StarlarkName(name),
		WrapperName:   "Wrap_" + name,
		ImplName:      "impl_" + name,
		CtorName:      "ctor_" + name,
		QualifiedType: types.TypeString(named, im.qualifier),
	}

	// Pre-scan whether any method is unexported so we don't emit unused result imports.
	for i := range iface.NumMethods() {
		f := iface.Method(i)
		if !f.Exported() || signatureHasUnexported(f.Type().(*types.Signature), tp) {
			imdl.HasUnexportedMethods = true
			break
		}
	}

	for i := range iface.NumMethods() {
		f := iface.Method(i)
		if !f.Exported() {
			continue
		}
		sig := f.Type().(*types.Signature)
		if signatureHasUnexported(sig, tp) {
			continue
		}
		call := buildCallModel(f.Name(), "m_"+name+"_"+f.Name(), sig, im)
		mm := InterfaceMethodModel{
			GoName:       f.Name(),
			StarlarkName: starlarkrt.StarlarkName(f.Name()),
			Call:         call,
		}

		if !imdl.HasUnexportedMethods {
			// Build Go signature for the Starlark-backed interface adapter.
			var paramParts []string
			params := sig.Params()
			for j := range params.Len() {
				p := params.At(j)
				pName := fmt.Sprintf("a%d", j)
				mm.ArgNames = append(mm.ArgNames, pName)
				if j == 0 && isContextType(p.Type()) {
					mm.HasContext = true
				}
				if sig.Variadic() && j == params.Len()-1 {
					elem := p.Type().(*types.Slice).Elem()
					paramParts = append(paramParts, pName+" ..."+types.TypeString(elem, im.qualifier))
				} else {
					paramParts = append(paramParts, pName+" "+types.TypeString(p.Type(), im.qualifier))
				}
			}
			mm.ParamList = "(" + strings.Join(paramParts, ", ") + ")"

			results := sig.Results()
			var resParts []string
			for j := range results.Len() {
				r := results.At(j)
				tStr := types.TypeString(r.Type(), im.qualifier)
				resParts = append(resParts, tStr)
				if j == results.Len()-1 && isErrorType(r.Type()) {
					mm.HasError = true
				} else {
					mm.NonErrCount++
					mm.ResultTypes = append(mm.ResultTypes, tStr)
				}
			}
			switch len(resParts) {
			case 0:
				mm.ResultList = ""
			case 1:
				mm.ResultList = resParts[0]
			default:
				mm.ResultList = "(" + strings.Join(resParts, ", ") + ")"
			}
		}
		imdl.Methods = append(imdl.Methods, mm)
	}

	slices.SortFunc(imdl.Methods, func(a, b InterfaceMethodModel) int {
		return cmp.Compare(a.StarlarkName, b.StarlarkName)
	})
	return imdl
}

func isContextType(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "context" && named.Obj().Name() == "Context"
}

func isErrorType(t types.Type) bool {
	return types.Identical(t, types.Universe.Lookup("error").Type())
}

func implementsStringer(t types.Type) bool {
	obj, _, _ := types.LookupFieldOrMethod(t, true, nil, "String")
	fn, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	sig := fn.Type().(*types.Signature)
	return sig.Params().Len() == 0 && sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), types.Typ[types.String])
}

func signatureHasUnexported(sig *types.Signature, curPkg *types.Package) bool {
	for i := range sig.Params().Len() {
		if hasUnexportedType(sig.Params().At(i).Type(), curPkg) {
			return true
		}
	}
	for i := range sig.Results().Len() {
		if hasUnexportedType(sig.Results().At(i).Type(), curPkg) {
			return true
		}
	}
	return false
}

func hasUnexportedType(t types.Type, curPkg *types.Package) bool {
	switch x := t.(type) {
	case *types.Named:
		if !x.Obj().Exported() && x.Obj().Pkg() != nil {
			return true
		}
		if args := x.TypeArgs(); args != nil {
			for i := range args.Len() {
				if hasUnexportedType(args.At(i), curPkg) {
					return true
				}
			}
		}
		return false
	case *types.Alias:
		if !x.Obj().Exported() && x.Obj().Pkg() != nil {
			return true
		}
		return hasUnexportedType(types.Unalias(x), curPkg)
	case *types.Pointer:
		return hasUnexportedType(x.Elem(), curPkg)
	case *types.Slice:
		return hasUnexportedType(x.Elem(), curPkg)
	case *types.Array:
		return hasUnexportedType(x.Elem(), curPkg)
	case *types.Map:
		return hasUnexportedType(x.Key(), curPkg) || hasUnexportedType(x.Elem(), curPkg)
	case *types.Chan:
		return hasUnexportedType(x.Elem(), curPkg)
	case *types.Signature:
		return signatureHasUnexported(x, curPkg)
	case *types.Struct:
		for i := range x.NumFields() {
			if hasUnexportedType(x.Field(i).Type(), curPkg) {
				return true
			}
		}
		return false
	case *types.Interface:
		for i := range x.NumMethods() {
			m := x.Method(i)
			if !m.Exported() {
				return true
			}
			if signatureHasUnexported(m.Type().(*types.Signature), curPkg) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func renderTemplate(tmplText string, model *PackageModel) ([]byte, error) {
	tmpl, err := template.New("starlarkgen").Funcs(templateFuncs).Parse(declsTemplate)
	if err != nil {
		return nil, fmt.Errorf("parse decls template: %w", err)
	}
	if _, err := tmpl.Parse(tmplText); err != nil {
		return nil, fmt.Errorf("parse template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, model); err != nil {
		return nil, fmt.Errorf("execute template: %w", err)
	}
	src, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated source: %w\n%s", err, buf.String())
	}
	return src, nil
}
