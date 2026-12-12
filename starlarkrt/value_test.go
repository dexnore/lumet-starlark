package starlarkrt

import (
	"context"
	"net"
	"testing"
	"time"

	ocispecs "github.com/opencontainers/image-spec/specs-go/v1"
	startime "go.starlark.net/lib/time"
	"go.starlark.net/starlark"
)

func TestStarlarkName(t *testing.T) {
	cases := map[string]string{
		"CopyDirContentsOnly":           "copy_dir_contents_only",
		"HTTPProxy":                     "http_proxy",
		"CDIDeviceName":                 "cdi_device_name",
		"With":                          "with_",
		"Async":                         "async_",
		"Def":                           "def_",
		"ResolveHTTPChecksumAlgoSHA256": "resolve_http_checksum_algo_sha256",
	}
	for in, want := range cases {
		if got := StarlarkName(in); got != want {
			t.Errorf("StarlarkName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUnpackSpecialTypes(t *testing.T) {
	thread := &starlark.Thread{Name: "test"}
	ctxKey := struct{}{}
	ctx := context.WithValue(context.Background(), ctxKey, "ok")
	ThreadWithContext(thread, ctx)

	gotCtx := ContextFromThread(thread)
	if gotCtx.Value(ctxKey) != "ok" {
		t.Fatalf("expected context value from thread")
	}

	ip, err := UnpackAs[net.IP](thread, starlark.String("127.0.0.1"))
	if err != nil || ip.String() != "127.0.0.1" {
		t.Fatalf("unexpected IP: %v, %v", ip, err)
	}

	now := time.Unix(1700000000, 0).UTC()
	gotTime, err := UnpackAs[time.Time](thread, startime.Time(now))
	if err != nil || !gotTime.Equal(now) {
		t.Fatalf("unexpected time: %v, %v", gotTime, err)
	}

	plat, err := UnpackAs[ocispecs.Platform](thread, starlark.String("linux/arm64"))
	if err != nil || plat.OS != "linux" || plat.Architecture != "arm64" {
		t.Fatalf("unexpected platform: %+v, %v", plat, err)
	}
}
