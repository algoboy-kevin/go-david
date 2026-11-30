package source

import (
	"errors"
	"testing"
)

func TestClean(t *testing.T) {
	accept := []struct {
		in   string
		want string
	}{
		{"docs/R14-x.yaml", "docs/R14-x.yaml"},
		{"a/b/c.md", "a/b/c.md"},
		{"R14.yaml", "R14.yaml"},
		{"a//b", "a/b"},
		{"./a/b", "a/b"},
		{"a/./b", "a/b"},
	}
	for _, c := range accept {
		got, err := Clean(c.in)
		if err != nil {
			t.Errorf("Clean(%q): error = %v, want %q", c.in, err, c.want)
			continue
		}
		if got != c.want {
			t.Errorf("Clean(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	reject := []string{
		"../x",
		"a/../../x",
		"a/b/..",
		"/etc/passwd",
		"",
		".",
		"a\x00b",
	}
	for _, in := range reject {
		got, err := Clean(in)
		if err == nil {
			t.Errorf("Clean(%q) = %q, nil; want an error", in, got)
			continue
		}
		if !errors.Is(err, ErrOutside) {
			t.Errorf("Clean(%q): error = %v, want ErrOutside", in, err)
		}
	}
}
