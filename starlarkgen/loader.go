package starlarkgen

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ep0ll/lumet-starlark/starlarkrt"
	"golang.org/x/tools/go/packages"
)

// GeneratorOptions configures loading and generating a Go package tree into Starlark-Go bindings.
type GeneratorOptions struct {
	SrcDir         string   // Directory containing the source Go module.
	Pattern        string   // Package pattern (e.g. "./client/llb/...").
	BaseImportPath string   // Base import path (e.g. "github.com/moby/buildkit/client/llb").
	OutDir         string   // Destination directory in target repo (e.g. "./llb").
	CommandLine    string   // Attribution string for generated file headers.
	Include        []string // Optional symbol include regexps.
	Exclude        []string // Optional symbol exclude regexps.
}

// GenerateTree loads all non-test packages matching opts.Pattern (excluding tests and testdata)
// and generates Starlark-Go wrapper files under opts.OutDir.
func GenerateTree(opts GeneratorOptions) ([]string, error) {
	pkgs, err := LoadPackages(opts.SrcDir, opts.Pattern)
	if err != nil {
		return nil, err
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no non-test packages found matching %q in %q", opts.Pattern, opts.SrcDir)
	}

	base := opts.BaseImportPath
	if base == "" {
		base = pkgs[0].PkgPath
	}

	outImportBase := "github.com/ep0ll/lumet-starlark/" + strings.TrimPrefix(filepath.ToSlash(filepath.Clean(opts.OutDir)), "./")

	relByPkg := make(map[string]string, len(pkgs))
	for _, pkg := range pkgs {
		rel := strings.TrimPrefix(pkg.PkgPath, base)
		relByPkg[pkg.PkgPath] = strings.TrimPrefix(rel, "/")
	}

	var generated []string
	for _, pkg := range pkgs {
		rel := relByPkg[pkg.PkgPath]

		var submodules []SubmoduleModel
		for _, child := range pkgs {
			childRel := relByPkg[child.PkgPath]
			if childRel == "" || childRel == rel {
				continue
			}
			parentOfChild := path.Dir(childRel)
			if parentOfChild == "." {
				parentOfChild = ""
			}
			if parentOfChild == rel {
				submodules = append(submodules, SubmoduleModel{
					Alias:        "sub_" + starlarkrt.StarlarkName(child.Name),
					ImportPath:   outImportBase + "/" + childRel,
					StarlarkName: starlarkrt.StarlarkName(child.Name),
				})
			}
		}

		destDir := filepath.Join(opts.OutDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			return nil, fmt.Errorf("mkdir %s: %w", destDir, err)
		}

		destPkg := pkg.Name
		cmdLine := opts.CommandLine
		if cmdLine == "" {
			cmdLine = "starlarkgen " + pkg.PkgPath
		}

		ext := Extractor{
			Dest:        destPkg,
			ModuleName:  starlarkrt.StarlarkName(destPkg),
			CommandLine: cmdLine,
			Include:     opts.Include,
			Exclude:     opts.Exclude,
		}

		var modBuf bytes.Buffer
		if err := ext.ExtractModuleFile(pkg.Types, &modBuf); err != nil {
			return nil, fmt.Errorf("extract module %s: %w", pkg.PkgPath, err)
		}
		modFile := filepath.Join(destDir, "module.go")
		if err := os.WriteFile(modFile, modBuf.Bytes(), 0o644); err != nil {
			return nil, fmt.Errorf("write %s: %w", modFile, err)
		}
		generated = append(generated, modFile)

		for i, file := range pkg.Syntax {
			baseName := filepath.Base(pkg.CompiledGoFiles[i])
			outFile := filepath.Join(destDir, baseName)
			var buf bytes.Buffer
			if err := ext.ExtractFile(pkg, file, &buf); err != nil {
				return nil, fmt.Errorf("extract %s (%s): %w", pkg.PkgPath, baseName, err)
			}
			if err := os.WriteFile(outFile, buf.Bytes(), 0o644); err != nil {
				return nil, fmt.Errorf("write %s: %w", outFile, err)
			}
			generated = append(generated, outFile)
		}

		var initBuf bytes.Buffer
		if err := ext.ExtractInitFileWithSubmodules(pkg.Types, submodules, &initBuf); err != nil {
			return nil, fmt.Errorf("extract init %s: %w", pkg.PkgPath, err)
		}
		initFile := filepath.Join(destDir, "zz_init.go")
		if err := os.WriteFile(initFile, initBuf.Bytes(), 0o644); err != nil {
			return nil, fmt.Errorf("write %s: %w", initFile, err)
		}
		generated = append(generated, initFile)
	}

	return generated, nil
}

// LoadPackages loads non-test Go packages matching pattern in srcDir,
// excluding test files, test packages, and testdata directories.
func LoadPackages(srcDir, pattern string) ([]*packages.Package, error) {
	cfg := &packages.Config{
		Mode: packages.NeedName |
			packages.NeedFiles |
			packages.NeedCompiledGoFiles |
			packages.NeedImports |
			packages.NeedDeps |
			packages.NeedTypes |
			packages.NeedSyntax |
			packages.NeedTypesInfo,
		Dir:   srcDir,
		Tests: false,
	}

	pkgs, err := packages.Load(cfg, pattern)
	if err != nil {
		return nil, fmt.Errorf("load packages %q: %w", pattern, err)
	}

	var out []*packages.Package
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return nil, fmt.Errorf("package %s errors: %v", pkg.PkgPath, pkg.Errors)
		}
		// Skip test-only directories (e.g. llbtest) and any testdata packages.
		if len(pkg.GoFiles) == 0 {
			continue
		}
		if slices.Contains(strings.Split(pkg.PkgPath, "/"), "testdata") {
			continue
		}
		out = append(out, pkg)
	}

	slices.SortFunc(out, func(a, b *packages.Package) int {
		return cmp.Compare(a.PkgPath, b.PkgPath)
	})
	return out, nil
}
