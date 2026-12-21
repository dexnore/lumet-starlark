package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/dexnore/lumet-starlark/starlarkgen"
)

func main() {
	var (
		srcDir   string
		pattern  string
		basePath string
		outDir   string
		include  string
		exclude  string
	)

	flag.StringVar(&srcDir, "src", "", "source directory containing the Go module")
	flag.StringVar(&pattern, "pkg", "./...", "Go package pattern to convert (supports .../ subpackages)")
	flag.StringVar(&basePath, "base", "", "base Go import path for computing relative output paths")
	flag.StringVar(&outDir, "out", ".", "destination root directory for generated Starlark-Go packages")
	flag.StringVar(&include, "include", "", "comma-separated regexps of exported symbols to include")
	flag.StringVar(&exclude, "exclude", "", "comma-separated regexps of exported symbols to exclude")
	flag.Parse()

	if flag.NArg() > 0 && pattern == "./..." {
		pattern = flag.Arg(0)
	}

	opts := starlarkgen.GeneratorOptions{
		SrcDir:         srcDir,
		Pattern:        pattern,
		BaseImportPath: basePath,
		OutDir:         outDir,
		CommandLine:    "starlarkgen -pkg " + pattern,
	}
	if include != "" {
		opts.Include = strings.Split(include, ",")
	}
	if exclude != "" {
		opts.Exclude = strings.Split(exclude, ",")
	}

	files, err := starlarkgen.GenerateTree(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "starlarkgen: %v\n", err)
		os.Exit(1)
	}
	for _, f := range files {
		fmt.Println(f)
	}
}
