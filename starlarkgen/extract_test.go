package starlarkgen

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadPackagesExcludesTestsAndTestdata(t *testing.T) {
	buildkitDir := filepath.Join("..", "..", "buildkit")
	if _, err := os.Stat(buildkitDir); err != nil {
		t.Skipf("buildkit repo not present at %s: %v", buildkitDir, err)
	}

	pkgs, err := LoadPackages(buildkitDir, "./client/llb/...")
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	got := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		got = append(got, p.PkgPath)
		for _, f := range p.GoFiles {
			if strings.HasSuffix(f, "_test.go") {
				t.Fatalf("unexpected test file included: %s", f)
			}
		}
		if strings.Contains(p.PkgPath, "testdata") || strings.HasSuffix(p.PkgPath, "llbtest") {
			t.Fatalf("unexpected test/testdata package included: %s", p.PkgPath)
		}
	}

	want := []string{
		"github.com/moby/buildkit/client/llb",
		"github.com/moby/buildkit/client/llb/imagemetaresolver",
		"github.com/moby/buildkit/client/llb/llbbuild",
		"github.com/moby/buildkit/client/llb/sourceresolver",
	}
	if len(got) != len(want) {
		t.Fatalf("got packages %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestExtractPackageUsesTextTemplateAndSnakeCase(t *testing.T) {
	pkgs, err := LoadPackages("./testdata/sample", "./...")
	if err != nil {
		t.Fatalf("LoadPackages sample failed: %v", err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("expected 1 sample package, got %d", len(pkgs))
	}

	var buf bytes.Buffer
	ext := Extractor{
		Dest:        "sample",
		CommandLine: "starlarkgen sample",
	}
	if err := ext.ExtractPackage(pkgs[0], &buf); err != nil {
		t.Fatalf("ExtractPackage failed: %v", err)
	}
	out := buf.String()

	required := []string{
		`Module.Members["default_port"]`,
		`Module.Members["default_config"]`,
		`Module.Members["new_server"]`,
		`Module.Members["server_config"]`,
		`Module.Members["with_"]`,
		`Module.Members["handler"]`,
		`Module.Members["port_number"]`,
		`"host_name??"`,
		`"max_conns??"`,
		`"with_tls??"`,
		`case "with_":`,
		`case "async_":`,
		`func (impl *impl_Handler) Handle(`,
	}
	for _, substr := range required {
		if !strings.Contains(out, substr) {
			t.Errorf("generated output missing %q\n--- output ---\n%s", substr, out)
		}
	}
}
