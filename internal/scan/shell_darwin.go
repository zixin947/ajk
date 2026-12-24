package scan

import (
	"os"
	"strings"
	"time"

	"mvdan.cc/sh/v3/syntax"
)

// Parse without executing commands. Only HOME is resolved. A dynamic path taints the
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
		case *syntax.ParamExp:
			if v.Param.Value != "HOME" || v.Exp != nil || v.Index != nil || v.Slice != nil || v.Length || v.Excl || v.Repl != nil || v.Names != 0 || v.Width {
				return unknownDir
			}
			h, e := os.UserHomeDir()
			if e != nil {
				return unknownDir
			}
			b.WriteString(h)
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
	return parseShell(cmd, d, at, true)
}
func parseShell(cmd, d string, at time.Time, nested bool) []action {
	if len(cmd) > 1<<20 {
		return nil
	}
	f, e := syntax.NewParser().Parse(strings.NewReader(cmd), "")
	if e != nil {
		return nil
	}
	var out []action
	var visit func(*syntax.Stmt)
	list := func(stmts []*syntax.Stmt) {
		for _, x := range stmts {
			visit(x)
		}
	}
	// A branch may not run. Do not carry its directory out as fact.
	branch := func(stmts []*syntax.Stmt) bool { old := d; list(stmts); changed := old != d; d = old; return changed }
	visit = func(st *syntax.Stmt) {
		if st == nil {
			return
		}
		switch c := st.Cmd.(type) {
		case *syntax.Block:
			list(c.Stmts)
		case *syntax.IfClause:
			changed := false
			for part := c; part != nil; part = part.Else {
				old := d
				list(part.Cond)
				list(part.Then)
				changed = changed || old != d
				d = old
			}
			if changed {
				d = unknownDir
			}
		case *syntax.CaseClause:
			changed := false
			for _, part := range c.Items {
				changed = branch(part.Stmts) || changed
			}
			if changed {
				d = unknownDir
			}
		case *syntax.ForClause:
			if branch(c.Do) {
				d = unknownDir
			}
		case *syntax.WhileClause:
			old := d
			list(c.Cond)
			list(c.Do)
			if old != d {
				d = unknownDir
			}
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
			syntax.Walk(c, func(n syntax.Node) bool {
				if sub, ok := n.(*syntax.CmdSubst); ok {
					branch(sub.Stmts)
					return false
				}
				return true
			})
			var args []string
			for _, w := range c.Args {
				args = append(args, word(w.Parts))
			}
			args = unwrap(args)
			if nested && len(args) >= 3 && (args[0] == "bash" || args[0] == "sh" || args[0] == "zsh") && (args[1] == "-c" || args[1] == "-lc") && !strings.Contains(args[2], unknownDir) {
				out = append(out, parseShell(args[2], d, at, false)...)
				return
			}
			if len(args) == 0 {
				return
			}
			if args[0] == "popd" {
				d = unknownDir
				return
			}
			if args[0] == "cd" || args[0] == "pushd" {
				if len(args) == 3 && args[1] == "--" {
					args = args[1:]
				}
				if len(args) == 2 && (args[1] == "~" || strings.HasPrefix(args[1], "~/")) {
					if h, e := os.UserHomeDir(); e == nil {
						args[1] = h + args[1][1:]
					}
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

func unwrap(args []string) []string {
	for len(args) > 0 {
		tool := args[0]
		switch tool {
		case "time", "env", "nohup", "command", "timeout", "gtimeout", "nice", "exec", "corepack", "caffeinate":
		default:
			if strings.Contains(tool, "=") {
				args = args[1:]
				continue
			}
			return args
		}
		args = args[1:]
		for len(args) > 0 && strings.HasPrefix(args[0], "-") {
			flag := args[0]
			args = args[1:]
			if flag == "--" {
				break
			}
			switch flag {
			case "-k", "-n", "-s", "-t", "-w", "-a", "--kill-after", "--signal", "--unset":
				if len(args) == 0 {
					return nil
				}
				args = args[1:]
			case "-u":
				if tool == "env" {
					if len(args) == 0 {
						return nil
					}
					args = args[1:]
				}
			}
		}
		if (tool == "timeout" || tool == "gtimeout") && len(args) > 0 {
			args = args[1:]
		}
	}
	return nil
}
