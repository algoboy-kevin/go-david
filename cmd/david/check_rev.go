package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/source"
)

// gitSource reads blobs at one revision through a single `git cat-file --batch`.
// It is built once per `check --rev` run; the gates package never sees git.
type gitSource struct{ files map[string][]byte }

// newGitSource runs `git ls-tree -r <rev>` once and then one `git cat-file
// --batch` fed the blob object names, per A6. A missing git binary or an
// unknown revision returns an error the caller turns into exit 2.
func newGitSource(dir, rev string) (*gitSource, error) {
	if strings.TrimSpace(rev) == "" {
		return nil, fmt.Errorf("empty revision")
	}
	listing, err := exec.Command("git", "-C", dir, "ls-tree", "-r", "-z", rev).Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-tree -r %s: %w", rev, err)
	}
	files := make(map[string][]byte)
	var shas []string
	pathsBySHA := make(map[string][]string)
	for _, record := range bytes.Split(listing, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		tab := bytes.IndexByte(record, '\t')
		if tab < 0 {
			continue
		}
		fields := strings.Fields(string(record[:tab]))
		if len(fields) != 3 || fields[1] != "blob" {
			continue
		}
		sha := fields[2]
		if _, seen := pathsBySHA[sha]; !seen {
			shas = append(shas, sha)
		}
		pathsBySHA[sha] = append(pathsBySHA[sha], string(record[tab+1:]))
	}
	if len(shas) == 0 {
		return &gitSource{files: files}, nil
	}

	cmd := exec.Command("git", "-C", dir, "cat-file", "--batch")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("git cat-file --batch stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("git cat-file --batch stdout: %w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("git cat-file --batch: %w", err)
	}

	// Feed the batch on a goroutine: git may answer while stdin is still being
	// written, and a single-pipe writer would deadlock on a full pipe buffer.
	fed := make(chan error, 1)
	go func() {
		defer stdin.Close()
		for _, sha := range shas {
			if _, err := io.WriteString(stdin, sha+"\n"); err != nil {
				fed <- err
				return
			}
		}
		fed <- nil
	}()

	reader := bufio.NewReader(stdout)
	fail := func(err error) (*gitSource, error) {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	for range shas {
		header, err := reader.ReadString('\n')
		if err != nil {
			return fail(fmt.Errorf("git cat-file --batch header: %w", err))
		}
		parts := strings.Fields(strings.TrimSpace(header))
		if len(parts) < 2 {
			return fail(fmt.Errorf("git cat-file --batch header %q: malformed", header))
		}
		if parts[1] == "missing" {
			continue // a vanished object must not fail the whole run
		}
		if len(parts) != 3 {
			return fail(fmt.Errorf("git cat-file --batch header %q: malformed", header))
		}
		size, err := strconv.Atoi(parts[2])
		if err != nil || size < 0 {
			return fail(fmt.Errorf("git cat-file --batch size %q: %w", parts[2], err))
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(reader, body); err != nil { // Reader.Read short-reads here (A6)
			return fail(fmt.Errorf("git cat-file --batch blob %s: %w", parts[0], err))
		}
		var newline [1]byte
		if _, err := io.ReadFull(reader, newline[:]); err != nil {
			return fail(fmt.Errorf("git cat-file --batch blob %s terminator: %w", parts[0], err))
		}
		if parts[1] == "blob" {
			for _, path := range pathsBySHA[parts[0]] {
				files[path] = append([]byte(nil), body...)
			}
		}
	}
	if err := <-fed; err != nil {
		return fail(fmt.Errorf("git cat-file --batch write: %w", err))
	}
	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("git cat-file --batch: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return &gitSource{files: files}, nil
}

// Read returns one path's bytes as they exist at the revision. The bool is
// false when the path is not in that tree.
func (g *gitSource) Read(path string) ([]byte, bool) {
	cleaned, err := source.Clean(path)
	if err != nil {
		return nil, false
	}
	body, ok := g.files[cleaned]
	return body, ok
}
