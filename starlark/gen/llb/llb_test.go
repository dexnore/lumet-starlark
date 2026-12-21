package llb_test

import (
	"context"
	"testing"

	"github.com/dexnore/lumet-starlark/starlark/gen/llb"
	"github.com/dexnore/lumet-starlark/starlark/gen/llb/imagemetaresolver"
	"github.com/dexnore/lumet-starlark/starlark/gen/llb/llbbuild"
	"github.com/dexnore/lumet-starlark/starlark/gen/llb/sourceresolver"
	"github.com/dexnore/lumet-starlark/starlarkrt"
	buildkitllb "github.com/moby/buildkit/client/llb"
	buildkitllbbuild "github.com/moby/buildkit/client/llb/llbbuild"
	"github.com/moby/buildkit/solver/pb"
	digest "github.com/opencontainers/go-digest"
	"go.starlark.net/starlark"
)

func execStarlark(t *testing.T, script string) starlark.StringDict {
	t.Helper()
	predeclared := starlark.StringDict{
		"llb":               llb.Module,
		"imagemetaresolver": imagemetaresolver.Module,
		"llbbuild":          llbbuild.Module,
		"sourceresolver":    sourceresolver.Module,
	}
	thread := &starlark.Thread{Name: t.Name()}
	starlarkrt.ThreadWithContext(thread, context.Background())
	globals, err := starlark.ExecFile(thread, "test.lpy", script, predeclared)
	if err != nil {
		t.Fatalf("starlark ExecFile failed: %v", err)
	}
	return globals
}

func TestLLBModuleSymbolsPresent(t *testing.T) {
	expectedLLB := []string{
		"image", "scratch", "local", "git", "http", "oci_layout", "merge", "diff",
		"copy", "mkdir", "mkfile", "rm", "symlink",
		"shlex", "shlexf", "args", "add_mount", "add_secret", "add_ssh_socket",
		"add_env", "dir", "user", "hostname", "network", "security", "with_",
		"readonly", "force_no_output",
		"copy_info", "proxy_env", "http_header", "constraints", "definition",
		"linux_amd64", "ignore_cache", "mark_image_internal",
		"net_mode_host", "net_mode_sandbox", "security_mode_sandbox",
		"ulimit_nofile", "resolve_mode_force_pull", "cache_mount_shared",
	}
	for _, name := range expectedLLB {
		if _, ok := llb.Module.Members[name]; !ok {
			t.Errorf("llb.Module missing expected snake_case member %q", name)
		}
	}

	for _, name := range []string{"default", "new", "with_default", "with_default_platform"} {
		if _, ok := imagemetaresolver.Module.Members[name]; !ok {
			t.Errorf("imagemetaresolver.Module missing %q", name)
		}
	}
	for _, name := range []string{"build", "new_build_op", "build_info", "with_constraints", "with_filename"} {
		if _, ok := llbbuild.Module.Members[name]; !ok {
			t.Errorf("llbbuild.Module missing %q", name)
		}
	}
	for _, name := range []string{"opt", "meta_response", "resolve_image_opt", "new_image_meta_resolver", "resolver_type_registry"} {
		if _, ok := sourceresolver.Module.Members[name]; !ok {
			t.Errorf("sourceresolver.Module missing %q", name)
		}
	}
}

func TestStarlarkBuildLLBGraph(t *testing.T) {
	script := `
ci = llb.copy_info(
    copy_dir_contents_only = True,
    create_dest_path = True,
    include_patterns = ["*.go"],
    exclude_patterns = ["*_test.go"],
)

pe = llb.proxy_env(
    http_proxy = "http://proxy.internal:8080",
    no_proxy = "localhost,127.0.0.1",
)

base = llb.image(
    "alpine:3.20",
    llb.linux_amd64,
    llb.resolve_mode_prefer_local,
    llb.with_custom_name("base-image"),
)

src = llb.local(
    "context",
    llb.exclude_patterns(["vendor"]),
    llb.differ(llb.diff_metadata, False),
)

fa = (
    llb.mkdir("/app", 0o755, llb.with_parents(True))
    .mkfile("/app/hello.txt", 0o644, "hello from starlark")
    .copy(src, "/", "/app", ci)
)

st = (
    base
    .add_env("APP_ENV", "prod")
    .add_envf("PORT", "%d", 8080)
    .dir("/app")
    .user("1000:1000")
    .hostname("lumet-host")
    .network(llb.net_mode_none)
    .security(llb.security_mode_sandbox)
    .add_ulimit(llb.ulimit_nofile, 1024, 2048)
    .add_extra_host("db.local", "127.0.0.1")
    .file(fa)
    .with_(llb.add_env("VIA_WITH", "1"))
    .with_(lambda s: s.add_env("VIA_LAMBDA", "2"))
)

es = st.run(
    llb.shlex("sh -c 'echo ok > /out/res'"),
    llb.with_proxy(pe),
    llb.readonly_root_fs(),
    llb.valid_exit_codes(0, 1),
    llb.add_mount("/cache", llb.scratch(), llb.as_persistent_cache_dir("go-build", llb.cache_mount_shared)),
    llb.add_mount("/ro", llb.scratch(), llb.readonly),
)
out_mount = es.add_mount("/out", llb.scratch())
final = llb.merge([es.root(), out_mount], llb.with_custom_name("final-merge"))

env_list = final.env()
app_env, has_app_env = env_list.get("APP_ENV")
lambda_env, has_lambda_env = final.get_env("VIA_LAMBDA")
cur_dir = final.get_dir()
cur_host = final.get_hostname()

defn = final.marshal(llb.linux_amd64)
head = defn.head()
pb_def = defn.to_pb()
`

	globals := execStarlark(t, script)

	if globals["app_env"].(starlark.String) != "prod" || !bool(globals["has_app_env"].(starlark.Bool)) {
		t.Fatalf("unexpected APP_ENV: %v, %v", globals["app_env"], globals["has_app_env"])
	}
	if globals["lambda_env"].(starlark.String) != "2" || !bool(globals["has_lambda_env"].(starlark.Bool)) {
		t.Fatalf("unexpected VIA_LAMBDA: %v, %v", globals["lambda_env"], globals["has_lambda_env"])
	}
	if globals["cur_dir"].(starlark.String) != "/app" {
		t.Fatalf("unexpected dir: %v", globals["cur_dir"])
	}
	if globals["cur_host"].(starlark.String) != "lumet-host" {
		t.Fatalf("unexpected hostname: %v", globals["cur_host"])
	}

	defn, err := starlarkrt.UnpackAs[*buildkitllb.Definition](nil, globals["defn"])
	if err != nil {
		t.Fatalf("unpack definition: %v", err)
	}
	if len(defn.Def) < 4 {
		t.Fatalf("expected at least 4 LLB ops in definition, got %d", len(defn.Def))
	}
	head, err := starlarkrt.UnpackAs[digest.Digest](nil, globals["head"])
	if err != nil || head == "" {
		t.Fatalf("expected non-empty head digest, got %q, err=%v", head, err)
	}
	pbDef, err := starlarkrt.UnpackAs[*pb.Definition](nil, globals["pb_def"])
	if err != nil || len(pbDef.Def) != len(defn.Def) {
		t.Fatalf("unexpected pb.Definition: %v", err)
	}
}

func TestStarlarkSubpackagesAndInterfaceImplementations(t *testing.T) {
	script := `
called = []

def resolve_image(ref, opt):
    called.append(ref)
    return (ref + "@sha256:0000000000000000000000000000000000000000000000000000000000000000", "sha256:0000000000000000000000000000000000000000000000000000000000000000", b'{"architecture":"amd64","os":"linux"}')

mr = sourceresolver.image_meta_resolver(resolve_image_config = resolve_image)
default_imr = imagemetaresolver.new(imagemetaresolver.with_default_platform("linux/amd64"))
with_default_opt = imagemetaresolver.with_default

def async_step(st, c):
    return st.add_env("ASYNC_DONE", "true")

st = (
    llb.image("busybox:latest", llb.with_meta_resolver(mr), llb.resolve_digest(True))
    .async_(async_step)
    .with_(llbbuild.build(llbbuild.with_filename("custom.llb")))
)

bi = llbbuild.build_info(definition_filename = "inline.llb")
opt = sourceresolver.opt(
    log_name = "test-log",
    image_opt = sourceresolver.resolve_image_opt(resolve_mode = "default", no_config = True),
)

defn = st.marshal()
async_env, has_async = st.get_env("ASYNC_DONE")
`

	globals := execStarlark(t, script)
	called := globals["called"].(*starlark.List)
	if called.Len() != 1 {
		t.Fatalf("expected Starlark image_meta_resolver callback to be invoked once, got %d", called.Len())
	}
	if globals["async_env"].(starlark.String) != "true" || !bool(globals["has_async"].(starlark.Bool)) {
		t.Fatalf("unexpected ASYNC_DONE: %v, %v", globals["async_env"], globals["has_async"])
	}
	defn, err := starlarkrt.UnpackAs[*buildkitllb.Definition](nil, globals["defn"])
	if err != nil {
		t.Fatalf("unpack definition: %v", err)
	}
	if len(defn.Def) == 0 {
		t.Fatalf("expected non-empty definition")
	}

	if _, err := starlarkrt.UnpackAs[buildkitllb.ImageMetaResolver](nil, globals["default_imr"]); err != nil {
		t.Fatalf("unpack default_imr: %v", err)
	}
	if _, err := starlarkrt.UnpackAs[buildkitllb.ImageOption](nil, globals["with_default_opt"]); err != nil {
		t.Fatalf("unpack with_default_opt: %v", err)
	}
	biVal, err := starlarkrt.UnpackAs[*buildkitllbbuild.BuildInfo](nil, globals["bi"])
	if err != nil || biVal.DefinitionFilename != "inline.llb" {
		t.Fatalf("unexpected BuildInfo: %v, %v", biVal, err)
	}
	optVal, err := globals["opt"].(starlark.HasAttrs).Attr("log_name")
	if err != nil || optVal.(starlark.String) != "test-log" {
		t.Fatalf("unexpected opt.log_name: %v, %v", optVal, err)
	}
}
