//go:build darwin || windows

package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// A command line holds 32767 characters. Leave room for quoting and options.
const batchLimit = 24000

// untracked returns which of the files git lists as neither tracked nor
// ignored. Names are relative to cwd, with slashes. It gives the answer of one
// call per file, in as few calls as fit.
func untracked(ctx context.Context, cwd string, files []string) map[string]bool {
	found := map[string]bool{}
	if len(files) == 0 || noRepo(cwd) {
		return found
	}
	usable, tested := true, false
	var ask func([]string)
	ask = func(batch []string) {
		if !usable || ctx.Err() != nil {
			return
		}
		out, err := git(ctx, cwd, append([]string{"--literal-pathspecs", "ls-files", "--others", "--exclude-standard", "-z", "--"}, batch...)...)
		if err == nil {
			for _, name := range strings.Split(out, "\x00") {
				if name != "" {
					found[name] = true
				}
			}
			return
		}
		// One bad name, such as a file in a submodule, fails the whole call.
		// Halve until it stands alone, unless the repository itself is unusable.
		if !tested {
			tested = true
			_, err = git(ctx, cwd, "rev-parse", "--is-inside-work-tree")
			usable = err == nil
		}
		if len(batch) > 1 {
			ask(batch[:len(batch)/2])
			ask(batch[len(batch)/2:])
		}
	}
	for start := 0; start < len(files); {
		end, size := start, 0
		for end < len(files) && (end == start || size+len(files[end])+3 <= batchLimit) {
			size += len(files[end]) + 3
			end++
		}
		ask(files[start:end])
		start = end
	}
	return found
}

func bare(dir string) bool {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
			return false
		}
		if filepath.Dir(dir) == dir {
			return true
		}
		dir = filepath.Dir(dir)
	}
}
