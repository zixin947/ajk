package leftover

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReviewInventoryIsNotReuse(t *testing.T) {
	for _, cmd := range []string{`rg -n function "$file"`, `Get-Content -LiteralPath "$file" | Select-Object -First 3`, `Get-FileHash "$file"`, `Read`, `python "$file"`, `rg foo "$file"; python "$file"`, `cat "$file" > out.txt`, `git add "$file"`} {
		t.Run(cmd, func(t *testing.T) {
			j := ago(t, 14, "Visualize monthly revenue")
			const name = `scratch\draw.py`
			scriptAt(j, name, `print(1)`)
			j.run(`python scratch/draw.py`)
			j.end("Done")
			before := inspectJob(j)
			if len(before) != 1 {
				t.Fatal(before)
			}
			j.began = time.Now().Add(-time.Hour)
			j.ask("Check files")
			if cmd == "Read" {
				j.tool("Read", map[string]any{"file_path": j.path(name)})
			} else {
				j.run(strings.ReplaceAll(cmd, "$file", j.path(name)))
			}
			j.end("Done")
			want := !strings.Contains(cmd, "python") && !strings.Contains(cmd, ">") && !strings.Contains(cmd, "git")
			if got := inspectJob(j); (len(got) == 1) != want || want && !got[0].At.Equal(before[0].At) {
				t.Fatalf("inventory=%v, got %+v", want, got)
			}
		})
	}
}

func TestReviewForeignInventory(t *testing.T) {
	j := ago(t, 12, "Analyze samples")
	scriptAt(j, "scratch/export.py", "print(42)")
	j.run("python scratch/export.py")
	j.end("Done")
	other := newJob(t, "codex")
	other.run(`rg -n output "` + j.path("scratch/export.py") + `"`)
	other.run(`rg 'alpha|beta' "` + j.path("scratch/export.py") + `"`)
	other.run(`go run ./reader.go "` + j.path("scratch/export.py") + `"`)
	other.end("Finished")
	v, err := Look(t.Context(), []string{j.root}, append(j.sessions(), other.sessions()...))
	if err != nil {
		t.Fatal(err)
	}
	events, _, _ := v.Observations(j.root, `scratch\export.py`)
	if !slices.ContainsFunc(events, func(e Observation) bool { return e.Action == "inspection" }) || len(v.Reviews(t.Context(), j.root, nil)) != 1 {
		t.Fatalf("inventory changed review results: %+v", events)
	}
	other.run(`python "` + j.path("scratch/export.py") + `"`)
	v, err = Look(t.Context(), []string{j.root}, append(j.sessions(), other.sessions()...))
	if err != nil || len(v.Reviews(t.Context(), j.root, nil)) != 0 {
		t.Fatal("real external execution is reuse", err)
	}
}

func TestLocalDependenciesAndDelivery(t *testing.T) {
	j := ago(t, 15, "Prepare monthly results")
	for file, data := range map[string]string{
		"scratch/mathlib.py": "def total(): pass", "scratch/plot.py": "print(1)",
		"scratch/debug.py": "pass", "other/mathlib.py": "pass",
		"scratch/runner.py":  "from .mathlib import total\n# import debug\nprint('import debug')",
		"process.py":         "from scratch import (  # )\n    analyze as run,\n    # debug,\n    totals,\n)\n'''\nfrom scratch import (\n debug,\n)\n'''",
		"scratch/analyze.py": "pass", "scratch/totals.py": "pass",
		"main.ts": `import './scratch/user.service'`, "scratch/user.service.ts": "export {}",
		"dashboard.py":      "import scratch.plot as plt",
		"deliverables.json": `{"files":[{"path":"scratch/sales.csv"},"../escape.txt"]}`,
		"scratch/sales.csv": "a,b", "scratch/private.csv": "a,b", "scratch/hash.pdf": "abc",
		"scratch/SHA256SUMS": strings.Repeat("1", 64) + "  hash.pdf\n",
		"sample.mp4":         "x", "inputs/sample.mp4": "y", "index.csv": "name\nsample.mp4\n",
	} {
		j.write(file, data)
	}
	j.end("Ready")
	v, err := Look(t.Context(), []string{j.root}, j.sessions())
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		`scratch\plot.py`: "import", `scratch\mathlib.py`: "import", `scratch\sales.csv`: "manifest",
		`scratch\hash.pdf`: "manifest", `sample.mp4`: "ambiguous",
		`scratch\analyze.py`: "import", `scratch\totals.py`: "import", `scratch\user.service.ts`: "import",
	} {
		r := v.References(j.root, name)
		if !slices.ContainsFunc(r, func(x Reference) bool { return x.To == name && x.Kind == want }) || want != "ambiguous" && !v.Stays(j.path(name)) {
			t.Errorf("%s: %s not resolved: %+v", name, want, r)
		}
	}
	for _, name := range []string{"scratch/private.csv", "other/mathlib.py", "scratch/debug.py"} {
		if v.Stays(j.path(name)) {
			t.Fatal("unrelated file", name)
		}
	}
}

// Generated expense reports, their rebuild tools and user inputs can all
// live in directories normally associated with short-lived files.
func TestLocalReportPipeline(t *testing.T) {
	j := ago(t, 12, "Generate a monthly statement")
	for name, text := range map[string]string{
		"src/report.ts":        `import { total } from "../tmp/total"`,
		"src/build.js":         `const csv = require('../tmp/csv')`,
		"run.cmd":              `python "%~dp0tmp\load.py"`,
		"tmp/load.py":          "print(1)",
		"tmp/csv.js":           "module.exports = {}",
		"tmp/total.ts":         "export const total = 1",
		"tmp/expenses.csv":     "amount\n2.40",
		"output/monthly.csv":   "total\n2.40",
		"output/manifest.json": `{"files":[{"path":"monthly.csv"}]}`,
	} {
		j.write(name, text)
	}
	j.end("Keep `tmp/expenses.csv` for later analysis.")
	v, err := Look(t.Context(), []string{j.root}, j.sessions())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tmp/load.py", "tmp/csv.js", "tmp/total.ts", "tmp/expenses.csv", "output/monthly.csv"} {
		if !v.Stays(j.path(name)) {
			t.Errorf("missing dependency or retained input: %s", name)
		}
	}
}

func TestLocalExportNeedsUniqueContemporaneousWrite(t *testing.T) {
	for _, mode := range []string{"written", "read", "ambiguous", "later"} {
		t.Run(mode, func(t *testing.T) {
			j := ago(t, 14, "Reconcile the accounts")
			code := `from settings import DEST
report = DEST / "quarter results.csv"
with report.open("w") as f:
    f.write("total")`
			if mode == "read" {
				code = strings.Replace(code, `"w"`, `"r"`, 1)
			}
			scriptAt(j, "tmp/summarize.py", code)
			j.run("python tmp/summarize.py")
			after := 8
			if mode == "later" {
				after = 300
			}
			j.made(thing{"reports/quarter results.csv", .01, after})
			if mode == "ambiguous" {
				j.made(thing{"archive/quarter results.csv", .01, after})
			}
			j.end("Finished")
			got := inspectJob(j)
			if len(got) != 1 || (got[0].Protection == "reproduce") != (mode == "written") || mode == "written" && got[0].Peer != j.path("reports/quarter results.csv") {
				t.Fatal(got)
			}
		})
	}
}

func TestRetentionPurpose(t *testing.T) {
	for _, text := range []string{"`scratch/archive.dat` 已保留供后续分析。", "`scratch/archive.dat` 留待追溯。", "Saved `scratch/archive.dat` for later analysis."} {
		j := ago(t, 15, "Prepare a report")
		j.write("scratch/archive.dat", "input")
		j.end(text)
		v, err := Look(t.Context(), []string{j.root}, j.sessions())
		if err != nil || !v.Stays(j.path("scratch/archive.dat")) {
			t.Fatal(text, err)
		}
	}
	if !kept("`scratch/archive.dat` 已保留在这里") || kept("已保留供后续分析") {
		t.Fatal("status and future use were confused")
	}
}

func TestRetentionParagraph(t *testing.T) {
	j := ago(t, 15, "Report the findings")
	j.write("tmp/raw-input/01.mp4", "input")
	j.end("原始素材和时间戳也已保留，方便后续分析。\n\n[打开原始素材](</" + strings.ReplaceAll(j.path("tmp/raw-input"), `\`, "/") + ">)")
	v, err := Look(t.Context(), []string{j.root}, j.sessions())
	if err != nil || !v.Stays(j.path("tmp/raw-input/01.mp4")) {
		t.Fatal("missing intent linked across paragraphs", err)
	}
}

func TestRetainedSingleScript(t *testing.T) {
	for _, handover := range []string{"Keep `tmp` for later analysis.", "保留供后续分析：\n- `tmp`"} {
		j := ago(t, 14, "Inspect the sample")
		scriptAt(j, "tmp/draw.py", "print(1)")
		j.run("python tmp/draw.py")
		j.end(handover)
		got := inspectJob(j)
		if len(got) != 1 || got[0].Kind != "script" || got[0].Protection != "retained" {
			t.Errorf("%q: %+v", handover, got)
		}
	}
}

func TestLocalUnattributedRecordings(t *testing.T) {
	j := ago(t, 12, "Review an experiment")
	for name, data := range map[string]string{
		"east":    `{"frames":4,"events":[[1,"begin"],[3,"end"]]}`,
		"west":    `{"capture_timestamps":[0,2,3,4]}`,
		"missing": `{"capture_timestamps":[null,2,3,4]}`,
		"wrong":   `{"frames":5,"events":[[1,0],[3,1]]}`,
		"bare":    `{"frames":4}`, "reversed": `{"capture_timestamps":[1,4,3,4]}`,
		"outside":   `{"frames":4,"events":[[1,0],[8,1]]}`,
		"delivered": `{"capture_timestamps":[1,2,3,4]}`,
	} {
		atTime(j, "tmp/batch/"+name+".mp4", atom("moov", track("vide", 4)), 4, 7)
		atTime(j, "tmp/batch/"+name+".json", []byte(data), 7, 7)
	}
	j.write("FILES.json", `{"Files":[{"Path":"tmp/batch/delivered.mp4"}]}`)
	v, err := Look(t.Context(), []string{j.root}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := v.Reviews(t.Context(), j.root, nil)
	if len(got) != 1 || !slices.Equal(got[0].Names, []string{"east.mp4", "west.mp4"}) || got[0].Protection != "source" || got[0].Agent != "" {
		t.Fatal(got)
	}
}

func TestLocalOutputLifecycle(t *testing.T) {
	for _, mode := range []string{"retry", "superseded", "undelivered", "sequence", "kept", "failed again", "site asset"} {
		t.Run(mode, func(t *testing.T) {
			j := ago(t, 12, "Produce the monthly animation")
			old, final := "tmp/overview-v1.mp4", "tmp/overview-v2.mp4"
			if mode == "sequence" {
				old, final = "tmp/part01.mp4", "tmp/part02.mp4"
			}
			if mode == "site asset" {
				j.write("index.html", `<video src="/tmp/overview-v1.mp4"></video>`)
				old, final = "public/"+old, "public/"+final
			}
			run := func(name string, failed bool) {
				j.run("ffmpeg -i input.mov " + name)
				if failed {
					j.lines[len(j.lines)-1] = strings.Replace(j.lines[len(j.lines)-1], `"tool_use_id"`, `"is_error":true,"tool_use_id"`, 1)
				}
				j.made(thing{name, .01, 8})
			}
			run(old, mode == "retry" || mode == "failed again")
			j.began = j.began.Add(time.Minute)
			run(final, mode == "failed again")
			switch mode {
			case "undelivered":
				j.end("Done")
			case "kept":
				j.end("Keep `" + old + "`. Final: `" + final + "`.")
			default:
				j.end("Final: `" + final + "`.")
			}
			got := inspectJob(j)
			if mode == "retry" || mode == "superseded" {
				if len(got) != 1 || got[0].Evidence != mode || got[0].Path != j.path(old) || got[0].Peer != j.path(final) {
					t.Fatal(got)
				}
			} else if slices.ContainsFunc(got, func(r Review) bool { return r.Kind == "versions" }) {
				t.Fatal(got)
			}
		})
	}
}

func TestLocalBrowserWorkspace(t *testing.T) {
	j := ago(t, 14, "Check the dashboard")
	for _, name := range []string{"Local State", "Default/Cookies", "Default/Cache/Cache_Data/index", "Default/Cache/Cache_Data/data_0", "Default/Cache/Cache_Data/data_1", "Default/Cache/Cache_Data/source.py"} {
		j.made(thing{"scratch/run/" + name, .001, 6})
	}
	j.run("msedge --headless --user-data-dir=scratch/run")
	j.end("Checked")
	got := inspectJob(j)
	if len(got) != 1 || got[0].Kind != "workspace" || len(got[0].Names) != 3 || got[0].Bytes != 3000 {
		t.Fatal(got)
	}
}
