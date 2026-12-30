package safety

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/scan"
)

// Match a complete absolute path argument or a file below it. ps joins
// arguments with spaces, so search the original line (paths may have spaces).
func mentionsPath(line, root string) bool {
	if !filepath.IsAbs(root) || root == "/" {
		return false
	}
	for start := 0; start < len(line); {
		n := strings.Index(line[start:], root)
		if n < 0 {
			return false
		}
		n += start
		end := n + len(root)
		if (n == 0 || strings.ContainsRune(" \t=\"'", rune(line[n-1]))) && (end == len(line) || strings.ContainsRune("/ \t\"'", rune(line[end]))) {
			return true
		}
		start = end
	}
	return false
}

func mentionsMacPath(line, path string) bool {
	if mentionsPath(line, path) {
		return true
	}
	if strings.HasPrefix(path, "/private/tmp/") || strings.HasPrefix(path, "/private/var/") {
		return mentionsPath(line, strings.TrimPrefix(path, "/private"))
	}
	return false
}

func usesRunner(i scan.Item, line string) bool {
	if !strings.HasPrefix(i.Tool, "pnpm-") || len(i.ExtraPaths) != 1 {
		return false
	}
	root := strings.ToLower(i.ExtraPaths[0])
	line = strings.ToLower(line)
	return mentionsMacPath(line, filepath.Join(root, "dlx")) || mentionsMacPath(line, filepath.Join(root, "v12/dlx"))
}

func projectRoot(item scan.Item) string {
	if item.ActivityRoot != "" {
		return item.ActivityRoot
	}
	return item.Project.Root
}

// Read command lines once for the entire candidate set. Keep only matching
// project roots. Never store arguments in the scan result or in history.
func projectCommands(ctx context.Context, items []scan.Item, dirs <-chan map[int]string) map[string]bool {
	if runtime.GOOS != "darwin" {
		return nil
	}
	roots := map[string]bool{}
	for _, item := range items {
		if item.Kind.BuildLike() || item.Kind == scan.Dependency {
			if root := projectRoot(item); filepath.IsAbs(root) {
				roots[root] = false
			}
		}
	}
	if len(roots) == 0 {
		return nil
	}
	c, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, "/bin/ps", "-axww", "-o", "pid=,command=")
	cmd.Dir = "/"
	out, err := cmd.Output()
	cwd := <-dirs
	var commands strings.Builder
	self := strconv.Itoa(os.Getpid())
	for line := range strings.SplitSeq(string(out), "\n") {
		pid, args, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok && pid != self {
			commands.WriteString(" ")
			commands.WriteString(args)
			id, _ := strconv.Atoi(pid)
			if dir := cwd[id]; dir != "" {
				// ps flattens argv. Only resolve path-like words, never bare
				// command names or flags that happen to name a project.
				for word := range strings.FieldsSeq(args) {
					if strings.HasPrefix(word, "-") {
						_, word, _ = strings.Cut(word, "=")
					}
					word = strings.Trim(word, "\"'")
					if !strings.Contains(word, "/") || filepath.IsAbs(word) || strings.Contains(word, "://") {
						continue
					}
					commands.WriteByte(' ')
					commands.WriteString(filepath.Join(dir, word))
				}
			}
			commands.WriteString(" ")
		}
	}
	text := strings.ToLower(commands.String())
	for root := range roots {
		roots[root] = err != nil || text == "" || mentionsMacPath(text, strings.ToLower(root))
	}
	return roots
}
