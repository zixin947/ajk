package scan

import (
	"strings"
	"time"

	"mvdan.cc/sh/v3/syntax"
)

// Parse without expanding or executing anything. A dynamic path taints the
// working directory until a literal absolute cd restores it.
const unknownDir = "\x00"

func word(parts []syntax.WordPart) string {
	var b strings.Builder
	for _, p := range parts {
		switch v := p.(type) {
		case *syntax.Lit:
			for s := v.Value; s != ""; s = s[1:] {
				if s[0] == '\\' && len(s) > 1 {
					s = s[1:]
				}
				b.WriteByte(s[0])
			}
		case *syntax.SglQuoted:
			b.WriteString(v.Value)
		case *syntax.DblQuoted:
			b.WriteString(word(v.Parts))
		default:
			return unknownDir
		}
	}
	return b.String()
}
func shellActions(cmd, d string, at time.Time) []action {
	if len(cmd) > 1<<20 {
		return nil
	}
	f, e := syntax.NewParser().Parse(strings.NewReader(cmd), "")
	if e != nil {
		return nil
	}
	var out []action
	var visit func(*syntax.Stmt)
	visit = func(st *syntax.Stmt) {
		if st == nil {
			return
		}
		switch c := st.Cmd.(type) {
		case *syntax.BinaryCmd:
			visit(c.X)
			visit(c.Y)
		case *syntax.Subshell:
			old := d
			for _, sub := range c.Stmts {
				visit(sub)
			}
			d = old
		case *syntax.TimeClause:
			visit(c.Stmt)
		case *syntax.CallExpr:
			var args []string
			for _, w := range c.Args {
				args = append(args, word(w.Parts))
			}
			for len(args) > 0 {
				switch args[0] {
				case "env", "nohup", "command", "time":
					args = args[1:]
					continue
				case "timeout":
					if len(args) < 2 {
						return
					}
					args = args[2:]
					continue
				}
				if strings.Contains(args[0], "=") {
					args = args[1:]
					continue
				}
				break
			}
			if len(args) == 0 {
				return
			}
			if args[0] == "cd" {
				if len(args) == 3 && args[1] == "--" {
					args = args[1:]
				}
				if len(args) != 2 || args[1] == "-" || strings.ContainsAny(args[1], "\x00~*?") {
					d = unknownDir
				} else {
					if d != unknownDir || strings.HasPrefix(args[1], "/") {
						d = resolveDir(d, args[1])
					}
				}
				return
			}
			if strings.Contains(d, unknownDir) {
				return
			}
			a := classify(args, d, at)
			if a.What != "" && !strings.ContainsAny(a.Dir, "\x00~*?") {
				out = append(out, a)
			}
		}
	}
	for _, st := range f.Stmts {
		visit(st)
	}
	return out
}
