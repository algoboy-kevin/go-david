package output

import (
	"fmt"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// escapeAnnotation implements GitHub's workflow-command escaping for the
// characters a message or property value must not contain literally.
func escapeAnnotation(s string) string {
	s = strings.ReplaceAll(s, "%", "%25")
	s = strings.ReplaceAll(s, "\r", "%0D")
	return strings.ReplaceAll(s, "\n", "%0A")
}

// Annotations renders findings as GitHub workflow-command lines, one per line,
// "\n"-terminated: "::error file=<path>,line=<n>::<message>" and the warning
// form. A finding with no file or no line prints "::error::<message>".
//
// A workspace.Finding carries no line number. When the file is known the
// renderer uses line=1 (the first line is the useful anchor for a whole-file
// finding); when the path is empty it omits the file=/line= block entirely.
func Annotations(findings []workspace.Finding) string {
	var b strings.Builder
	for _, f := range findings {
		level := "error"
		if f.Severity == workspace.SevWarning {
			level = "warning"
		}
		message := escapeAnnotation(f.Message)
		if f.File == "" {
			fmt.Fprintf(&b, "::%s::%s\n", level, message)
			continue
		}
		fmt.Fprintf(&b, "::%s file=%s,line=1::%s\n", level, escapeAnnotation(f.File), message)
	}
	return b.String()
}
