package scan

import (
	"path/filepath"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Deliberately limited to straight-line commands. Never evaluate shell text,
// expand the caller's environment or infer a target from adjacent arguments.
func creationArgs(cmd string) map[string]creation {
	out := map[string]creation{}
	if len(cmd) > 1<<20 {
		return out
	}
	file, err := syntax.NewParser().Parse(strings.NewReader(cmd), "")
	if err != nil {
		return out
	}
	vars := map[string]string{}
	var literal func([]syntax.WordPart) string
	literal = func(parts []syntax.WordPart) string {
		var b strings.Builder
		for _, p := range parts {
			switch v := p.(type) {
			case *syntax.Lit:
				if strings.ContainsAny(v.Value, "\\*?[]") {
					return ""
				}
				b.WriteString(v.Value)
			case *syntax.SglQuoted:
				b.WriteString(v.Value)
			case *syntax.DblQuoted:
				x := literal(v.Parts)
				if x == "" {
					return ""
				}
				b.WriteString(x)
			case *syntax.ParamExp:
				if v.Excl || v.Length || v.Width || v.Index != nil || v.Slice != nil || v.Repl != nil || v.Exp != nil || v.Names != 0 || vars[v.Param.Value] == "" {
					return ""
				}
				b.WriteString(vars[v.Param.Value])
			default:
				return ""
			}
			if b.Len() > 4096 {
				return ""
			}
		}
		return b.String()
	}
	captured := false
	printed := false

	var visit func(*syntax.Stmt)
	visit = func(st *syntax.Stmt) {
		call, ok := st.Cmd.(*syntax.CallExpr)
		if !ok || st.Background || st.Negated || len(st.Redirs) != 0 {
			clear(vars)
			return
		}
		if len(call.Args) == 0 {
			for _, a := range call.Assigns {
				if a.Name == nil || a.Append || a.Index != nil || a.Value == nil {
					clear(vars)
					return
				}
				if len(a.Value.Parts) == 1 {
					if sub, ok := a.Value.Parts[0].(*syntax.CmdSubst); ok && len(sub.Stmts) == 1 {
						if inner, ok := sub.Stmts[0].Cmd.(*syntax.CallExpr); ok && len(inner.Args) > 0 && literal(inner.Args[0].Parts) == "mktemp" {

							printed = printsCapture(file.Stmts, a.Name.Value)
							captured = true
							visit(sub.Stmts[0])
						}
					}
				}
				vars[a.Name.Value] = literal(a.Value.Parts)
			}
			return
		}
		defer clear(vars)
		if len(call.Assigns) > 0 {
			return
		}
		name := literal(call.Args[0].Parts)
		args := call.Args[1:]
		if (name != "mktemp" && name != "/usr/bin/mktemp") || len(args) != 2 || literal(args[0].Parts) != "-d" {
			return
		}
		value := tempPath(literal(args[1].Parts))
		if filepath.IsAbs(value) && tempLocation(value) && strings.HasSuffix(value, "X") {
			out[value] = creation{Template: true, Captured: captured, Printed: printed}
		}
	}
	for _, st := range file.Stmts {
		call, ok := st.Cmd.(*syntax.CallExpr)
		if !ok || st.Background || st.Negated || len(st.Redirs) > 0 {
			break
		}
		// A substitution can change execution flow. Only consider the
		// supported mktemp assignment itself, never statements after it.
		substitution := false
		syntax.Walk(call, func(node syntax.Node) bool {
			if _, ok := node.(*syntax.CmdSubst); ok {
				substitution = true
				return false
			}
			return true
		})
		if substitution {
			if len(call.Args) == 0 && len(call.Assigns) == 1 {
				visit(st)
			}
			break
		}
		if len(call.Args) > 0 {
			switch literal(call.Args[0].Parts) {
			case "", "set", "false", "trap", "unset", "exit", "return", "exec", "alias", "eval", "source", ".":
				return out
			}
		}
		visit(st)
	}
	return out
}

// Only an unconditional printer of the unchanged variable counts.
func printsCapture(stmts []*syntax.Stmt, name string) bool {
	assigned := false
	for _, st := range stmts {
		call, ok := st.Cmd.(*syntax.CallExpr)
		if !ok || st.Background || st.Negated || len(st.Redirs) > 0 {
			return false
		}
		if len(call.Args) == 0 {
			if assigned {
				return false
			}
			for _, a := range call.Assigns {
				if a.Name != nil && a.Name.Value == name {
					assigned = true
				}
			}
			continue
		}
		if len(call.Assigns) > 0 {
			return false
		}
		args := call.Args[1:]
		switch call.Args[0].Lit() {
		case "chmod", "cd", "sleep", "true", "mkdir", "/bin/mkdir":
			continue
		case "printf":
			if len(args) != 2 {
				return false
			}
			format := args[0].Lit()
			if len(args[0].Parts) == 1 {
				if q, ok := args[0].Parts[0].(*syntax.SglQuoted); ok {
					format = q.Value
				} else if q, ok := args[0].Parts[0].(*syntax.DblQuoted); ok && len(q.Parts) == 1 {
					if lit, ok := q.Parts[0].(*syntax.Lit); ok {
						format = lit.Value
					}
				}
			}
			if format != "%s" && format != `%s\n` {
				return false
			}
			args = args[1:]
		case "echo":
		default:
			return false
		}
		if !assigned || len(args) != 1 {
			return false
		}
		parts := args[0].Parts
		if len(parts) == 1 {
			if q, ok := parts[0].(*syntax.DblQuoted); ok {
				parts = q.Parts
			}
		}
		if len(parts) != 1 {
			return false
		}
		v, ok := parts[0].(*syntax.ParamExp)
		if !ok || !plainVariable(v, name) {
			return false
		}
		return true
	}
	return false
}

func plainVariable(v *syntax.ParamExp, name string) bool {
	return v.Param.Value == name && !v.Excl && !v.Length && !v.Width && v.Index == nil && v.Slice == nil && v.Repl == nil && v.Exp == nil && v.Names == 0
}
