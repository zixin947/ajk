package leftover

import (
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"

	"mvdan.cc/sh/v3/syntax"
)

// outputs keeps destinations separate from paths merely mentioned by a command.
// Parse only simple calls and chains. In particular, never search a quoted
// argument or the unused body of a shell function for a command to run.
func (h *hearer) outputs(run int, text, cwd string) {
	h.destinations(run, text, cwd, false)
}

// Extra shell syntax accepted for review must not supply cleanup evidence.
func (h *hearer) destinations(run int, text, cwd string, reviewOnly bool) {
	if len(text) > 64<<10 {
		return
	}
	if rest, ok := strings.CutPrefix(strings.TrimSpace(shellSetup.ReplaceAllString(text, "")), "& "); ok {
		text, reviewOnly = rest, true
	}
	text = expand(working.ReplaceAllLiteralString(alien_.ReplaceAllLiteralString(text, "?"), "./"))
	f, err := syntax.NewParser().Parse(strings.NewReader(text), "")
	if err != nil {
		return
	}
	from := h.woods.at(cwd)
	var visit func(*syntax.Stmt)
	visit = func(s *syntax.Stmt) {
		if s.Negated || s.Background {
			from = nil
			return
		}
		switch c := s.Cmd.(type) {
		case *syntax.BinaryCmd:
			if c.Op != syntax.AndStmt {
				from = nil
				return
			}
			visit(c.X)
			visit(c.Y)
		case *syntax.CallExpr:
			if len(c.Args) == 0 {
				return
			}
			args := make([]string, len(c.Args))
			for i, a := range c.Args {
				// Keep Windows backslashes, which sh treats as escapes.
				args[i] = strings.Trim(text[a.Pos().Offset():a.End().Offset()], `"'`)
			}
			exe := strings.TrimSuffix(strings.ToLower(path.Base(slashes(args[0], false))), ".exe")
			if run >= 0 && from != nil {
				switch exe {
				case "py", "python", "python3", "pythonw":
					h.moduleUse(from, pythonArgs(args[1:]))
				}
				if script := invocation(exe, args); script != "" && s.End() == f.Stmts[len(f.Stmts)-1].End() {
					if n := h.location(from, script); n != nil && !n.dir && h.woods.tree(n) == h.woods.tree(from) {
						h.t.orders = append(h.t.orders, order{n: n, run: run, at: h.now, launch: true})
					}
				}
				if n := h.location(from, strings.ToLower(args[0])); !reviewOnly && n != nil && !n.dir && kindOf(n.name) == program {
					h.t.orders = append(h.t.orders, order{n: n, run: run, at: h.now, exec: true})
				}
			}
			if leads[exe] && len(args) > 1 {
				switch exe {
				case "cd", "pushd", "set-location", "sl", "push-location":
					from = h.location(from, strings.ToLower(args[len(args)-1]))
				default:
					from = nil
				}
				return
			}
			if reviewOnly {
				return
			}
			var work [workCount]bool
			switch exe {
			case "curl", "wget", "invoke-webrequest", "iwr", "invoke-restmethod", "irm":
				work[fetch] = true
			case "tar", "7z", "7za", "unzip", "expand-archive":
				if !works[unpack].MatchString(strings.ToLower(strings.Join(args, " "))) {
					return
				}
				work[unpack] = true
			case "ffmpeg", "chrome", "msedge":
				work[render] = true
			case "compress-archive":
				work[packing] = true
			default:
				return
			}
			if exe == "curl" && slices.ContainsFunc(args[1:], func(arg string) bool {
				return arg == "-h" || arg == "--help" || arg == "-V" || arg == "--version"
			}) {
				return
			}
			if exe == "tar" && slices.ContainsFunc(args[1:], func(arg string) bool {
				flag, _, _ := strings.Cut(arg, "=")
				return flag == "-O" || flag == "--to-stdout" || strings.HasPrefix(flag, "-") && !strings.HasPrefix(flag, "--") && strings.Contains(flag[1:], "O")
			}) {
				return // the archive is printed, not unpacked to disk
			}
			add := func(name string) {
				h.destination(from, strings.ToLower(name), order{run: run, at: h.now, output: true, work: work})
			}
			if exe == "expand-archive" && len(args) == 3 && !strings.HasPrefix(args[1], "-") && !strings.HasPrefix(args[2], "-") {
				add(args[2])
				return
			}
			remote, prefix := exe == "wget", ""
			for i := 1; i < len(args); i++ {
				flag, value, inline := strings.Cut(args[i], "=")
				switch {
				case exe == "curl" && (flag == "-LO" || flag == "-O" || flag == "--remote-name"):
					remote = true
					continue
				case exe == "wget" && flag == "-P":
					if i+1 < len(args) {
						i++
						prefix = args[i]
					}
					continue
				case exe == "curl" && (flag == "-o" || flag == "--output"),
					exe == "wget" && (flag == "-O" || flag == "--output-document"),
					work[fetch] && exe != "curl" && exe != "wget" && strings.EqualFold(flag, "-OutFile"),
					(exe == "expand-archive" || exe == "compress-archive") && strings.EqualFold(flag, "-DestinationPath"),
					(exe == "chrome" || exe == "msedge") && flag == "--user-data-dir",
					exe == "tar" && flag == "-C", exe == "unzip" && flag == "-d":
					remote = false
				default:
					if (exe == "7z" || exe == "7za") && strings.HasPrefix(flag, "-o") {
						add(flag[2:])
					}
					continue
				}
				if !inline && i+1 < len(args) {
					i++
					value = args[i]
				}
				add(strings.Trim(value, `"'`))
			}
			if remote {
				if u, err := url.Parse(args[len(args)-1]); err == nil && (u.Scheme == "https" || u.Scheme == "http") && !strings.HasSuffix(u.Path, "/") {
					add(path.Join(prefix, path.Base(u.Path)))
				}
			}
			if exe == "ffmpeg" && len(args) > 2 && args[len(args)-2] != "-i" {
				add(args[len(args)-1])
			}
		default:
			// A control-flow construct may run a cd on a branch we cannot
			// evaluate. Relative outputs after it have no trustworthy cwd.
			from = nil
		}
	}
	for _, stmt := range f.Stmts {
		visit(stmt)
	}
}

// A literal -m invocation is evidence of reuse, not evidence the module
// produced any nearby files. Do not run Python or search installed packages.
func (h *hearer) moduleUse(from *node, args []string) {
	if len(args) < 2 || args[0] != "-m" {
		return
	}
	for part := range strings.SplitSeq(args[1], ".") {
		if part == "" {
			return
		}
		for i, r := range part {
			if r != '_' && !unicode.IsLetter(r) && !(i > 0 && unicode.IsDigit(r)) {
				return
			}
		}
	}
	path := strings.ToLower(strings.ReplaceAll(args[1], ".", "/"))
	for _, suffix := range []string{".py", "/__main__.py", "/__init__.py"} {
		if n := from.down(path + suffix); n != nil && !n.dir {
			h.t.uses = append(h.t.uses, used{n, use{at: h.now, by: h.id, sure: true}})
		}
	}
}

func (h *hearer) location(from *node, name string) *node {
	name = path.Clean(slashes(name, false))
	if len(name) >= 3 && name[1:3] == ":/" {
		return h.woods.at(name)
	}
	if len(name) >= 3 && name[0] == '/' && name[2] == '/' {
		return h.woods.at(name[1:2] + ":" + name[2:])
	}
	if from == nil || strings.HasPrefix(name, "/") || name == ".." || strings.HasPrefix(name, "../") {
		return nil
	}
	if name == "." {
		return from
	}
	return from.down(name)
}

func (h *hearer) destination(from *node, name string, o order) {
	dir, base := path.Split(slashes(name, false))
	parent := h.location(from, dir)
	if parent == nil || !parent.dir {
		return
	}
	if n := parent.kids[base]; n != nil {
		o.n = n
		h.t.orders = append(h.t.orders, o)
	} else if m := series.FindStringSubmatch(base); m != nil {
		for name, n := range parent.kids {
			if matchesNumber(name, m) {
				o.n = n
				h.t.orders = append(h.t.orders, o)
			}
		}
	}
}
