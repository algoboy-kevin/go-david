package main

import (
	"runtime/debug"
	"testing"
)

// The linker stamp is the fallback for builds without module metadata — the
// `go build ./cmd/david` case, which is what a contributor runs. BuildInfo wins
// whenever it carries a real version, so `go install ...@latest` is not shadowed.
func TestVersionPrefersBuildInfoThenLinkerStamp(t *testing.T) {
	old := linkerVersion
	t.Cleanup(func() { linkerVersion = old })

	tests := []struct {
		name string
		link string
		bi   *debug.BuildInfo
		ok   bool
		want string
	}{
		{name: "no metadata, no stamp", link: "", bi: nil, ok: false, want: "dev"},
		{name: "no metadata, stamped", link: "v1.0.0", bi: nil, ok: false, want: "v1.0.0"},
		{name: "devel build, stamped", link: "v1.0.0", bi: &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, ok: true, want: "v1.0.0"},
		{name: "devel build, no stamp", link: "", bi: &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, ok: true, want: "dev"},
		{name: "module version wins over the stamp", link: "v0.0.0-stamp", bi: &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}}, ok: true, want: "v1.2.3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			linkerVersion = tt.link
			if got := versionFromBuildInfo(tt.bi, tt.ok).Version; got != tt.want {
				t.Errorf("version = %q, want %q", got, tt.want)
			}
		})
	}
}
