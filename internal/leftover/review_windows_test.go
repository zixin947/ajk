package leftover

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

func scriptAt(j *job, name, text string) {
	testenv.Aged(j.t, j.path(name), int64(len(text)), j.began)
	j.write(name, text)
	if err := os.Chtimes(j.path(name), j.began, j.began); err != nil {
		j.t.Fatal(err)
	}
}

func inspectJob(j *job) []Review {
	j.t.Helper()
	v, err := Look(j.t.Context(), []string{j.root}, j.sessions())
	if err != nil {
		j.t.Fatal(err)
	}
	if got, err := v.Find(j.t.Context(), j.root, nil); err != nil || len(got) != 0 {
		j.t.Fatal("review evidence changed the cleanup list", got, err)
	}
	return v.Reviews(j.t.Context(), j.root, nil)
}

func TestReviewScriptOutputs(t *testing.T) {
	j := ago(t, 12, "Prepare a weather report")
	scriptAt(j, `tmp\plot.py`, `out = Path("tmp/tiles")
for i in range(6): fig.savefig(out / f"tile_{i:04d}.png")`)
	j.run(`& "C:\Tools\python.exe" -X utf8 -u "tmp\plot.py"`)
	j.made(thing{`tmp\tiles\tile_0001.png`, .01, 5}, thing{`tmp\tiles\tile_0002.png`, .02, 6},
		thing{`tmp\tiles\tile_0003.png`, .01, 110}, thing{`tmp\tiles\family01.png`, .1, 7},
		thing{`tmp\tiles\family02.png`, .2, 8}, thing{`tmp\tiles\tile_0004.png`, .01, 9})
	changed := j.began.Add(3 * time.Hour)
	if err := os.Chtimes(j.path(`tmp\tiles\tile_0004.png`), changed, changed); err != nil {
		t.Fatal(err)
	}
	j.end("The report is ready.")
	got := inspectJob(j)
	if len(got) != 2 || got[0].Kind != "frames" || got[0].Script != j.path(`tmp\plot.py`) || got[0].Bytes != 30000 ||
		!slices.Equal(got[0].Names, []string{"tile_0001.png", "tile_0002.png"}) || got[1].Kind != "script" {
		t.Fatalf("%+v", got)
	}
	j.write("dashboard.py", `from tmp.plot import render`)
	if got := inspectJob(j); len(got) != 1 || got[0].Kind != "frames" {
		t.Fatal("a Python import must protect the script", got)
	}
}

func TestReviewRequiresExecutionAndCompletion(t *testing.T) {
	for _, mode := range []string{"finished", "error", "missing", "aborted", "input", "branch", "keep", "handed", "recent", "reused"} {
		t.Run(mode, func(t *testing.T) {
			days := 10
			if mode == "recent" {
				days = 1
			}
			j := ago(t, days, "Summarize results")
			scriptAt(j, `scratch\count.js`, `console.log(1)`)
			cmd := "node scratch/count.js"
			switch mode {
			case "input":
				cmd = "node list.js scratch/count.js"
			case "branch":
				cmd = "false || node scratch/count.js"
			}
			j.run(cmd)
			if mode == "error" {
				j.lines[len(j.lines)-1] = strings.Replace(j.lines[len(j.lines)-1], `"tool_use_id"`, `"is_error":true,"tool_use_id"`, 1)
			}
			if mode == "missing" {
				j.lines = j.lines[:len(j.lines)-1]
			}
			switch mode {
			case "aborted":
			case "keep":
				j.end("Keep scratch/count.js")
			case "handed":
				j.end("Your deliverable is `scratch/count.js`.")
			default:
				j.end("Ready")
			}
			if mode == "reused" {
				j.began = j.began.Add(time.Hour * 24)
				j.ask("Count again")
				j.run(cmd)
				j.end("Finished")
			}
			got := inspectJob(j)
			if len(got) != 0 && mode != "finished" || mode == "finished" && len(got) != 1 {
				t.Fatal(got)
			}
		})
	}
}

func TestReviewDisplayedCommand(t *testing.T) {
	for _, mode := range []string{"success", "exit header", "input", "computed", "multiple", "failed", "no result", "imported", "reused"} {
		t.Run(mode, func(t *testing.T) {
			j := newJob(t, "codex")
			j.began, j.lines = time.Now().Add(-12*24*time.Hour), nil
			j.ask("Summarize the samples")
			scriptAt(j, "scratch/measure.py", `print(42)`)
			j.line(time.Second, map[string]any{"type": "response_item", "payload": map[string]any{
				"type": "custom_tool_call", "name": "apply_patch", "input": "*** Add File: scratch/measure.py\n+print(42)"}})
			call := `text(await tools.exec_command({cmd:"& 'C:/Tools/python.exe' -u scratch/measure.py", yield_time_ms:1000}));`
			result := `{"chunk_id":"a","exit_code":0,"output":"42"}`
			switch mode {
			case "input":
				call = strings.Replace(call, "-u", "other.py", 1)
			case "computed":
				call = strings.Replace(call, `-u scratch/measure.py"`, `-u scratch/measure.py" + more`, 1)
			case "multiple":
				call += call
			case "failed":
				result = `{"chunk_id":"a","exit_code":2,"output":"Exit code: 0"}`
			case "imported":
				j.write("main.py", `from scratch.measure import read`)
			}
			var output any = []any{map[string]string{"type": "input_text", "text": result}}
			switch mode {
			case "exit header":
				output = "Process exited with code 0\nOutput:\n42"
			case "no result":
				output = "Output:\nProcess exited with code 0"
			}
			j.line(2*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{
				"type": "custom_tool_call", "name": "exec", "call_id": "call", "input": call}})
			j.line(5*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{
				"type": "custom_tool_call_output", "call_id": "call", "output": output}})
			j.end("Results ready")
			if mode == "reused" {
				j.began = j.began.Add(24 * time.Hour)
				j.ask("Measure again")
				j.run("python scratch/measure.py")
				j.end("Done")
			}
			got := inspectJob(j)
			if mode == "success" || mode == "exit header" {
				if len(got) != 1 || got[0].Kind != "script" || got[0].Path != j.path("scratch/measure.py") {
					t.Fatal(got)
				}
			} else if len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestReviewBackgroundCapture(t *testing.T) {
	for _, mode := range []string{"done", "other process", "failed", "no exit", "unrelated helper"} {
		t.Run(mode, func(t *testing.T) {
			j := newJob(t, "codex")
			j.began, j.lines = time.Now().Add(-3*24*time.Hour), nil
			j.ask("Make a demo")
			wrapper := `$driver = Join-Path $PSScriptRoot 'render.py'
$params = @('"' + $driver + '"') + $args
$job = Start-Process -FilePath python -ArgumentList $params -PassThru
$job.WaitForExit()`
			if mode == "unrelated helper" {
				wrapper = strings.Replace(wrapper, "-ArgumentList $params", "-ArgumentList $other", 1)
			}
			scriptAt(j, `tmp\launch.ps1`, wrapper)
			scriptAt(j, `tmp\render.py`, `directory=Path("tmp/chunks")
capture_video(directory)`)
			line := func(at int, payload map[string]any) {
				j.line(time.Duration(at)*time.Second, map[string]any{"type": "response_item", "payload": payload})
			}
			line(1, map[string]any{"type": "custom_tool_call", "name": "apply_patch", "input": "*** Add File: tmp/render.py\n+..."})
			line(2, map[string]any{"type": "custom_tool_call", "name": "exec", "call_id": "start", "input": `await tools.exec_command({cmd:"pwsh -File tmp/launch.ps1"})`})
			line(3, map[string]any{"type": "custom_tool_call_output", "call_id": "start", "output": "Process running with session ID 87\nOutput:\n"})
			j.made(thing{`tmp\chunks\seg01.webm`, .1, 8}, thing{`tmp\chunks\seg01.json`, .001, 9}, thing{`tmp\chunks\seg02.webm`, .2, 11}, thing{`tmp\chunks\seg02.json`, .002, 12}, thing{`tmp\chunks\seg03.webm`, .12, 10})
			id := 87
			if mode == "other process" {
				id++
			}
			args, _ := json.Marshal(map[string]any{"session_id": id})
			line(5, map[string]any{"type": "function_call", "name": "write_stdin", "call_id": "poll", "arguments": string(args)})
			result := "Process exited with code 0\nOutput:\n"
			if mode == "failed" {
				result = "Exit code: 2\nOutput:\nProcess exited with code 0"
			}
			if mode == "no exit" {
				result = "Process running with session ID 87\nOutput:\nProcess exited with code 0"
			}
			line(19, map[string]any{"type": "function_call_output", "call_id": "poll", "output": result})
			j.end("Demo finished")
			got := inspectJob(j)
			if mode == "done" {
				if len(got) != 1 || got[0].Kind != "recordings" || got[0].Sidecars != 2 || got[0].Launcher != j.path(`tmp\launch.ps1`) || got[0].Script != j.path(`tmp\render.py`) || len(got[0].Names) != 2 {
					t.Fatal(got)
				}
			} else if len(got) > 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestReviewDetachedIndex(t *testing.T) {
	j := ago(t, 4, "Render slides")
	code := `folder = Path("tmp/gallery")
key = f"slide-{len(frames):04}.jpg"
photo.save(folder/key)
(folder/"contents.json").write_text(json.dumps(frames))`
	scriptAt(j, `tmp\export.py`, code)
	j.tool("Write", map[string]any{"file_path": j.path(`tmp\export.py`), "content": code})
	j.began = j.began.Add(21 * time.Second)
	j.run("python tmp/export.py")
	j.made(thing{`tmp\gallery\slide-0001.jpg`, .1, 35}, thing{`tmp\gallery\slide-0002.jpg`, .2, 36}, thing{`tmp\gallery\slide-0003.jpg`, .1, 37}, thing{`tmp\gallery\private1.jpg`, .1, 38})
	j.began = j.began.Add(time.Minute)
	scriptAt(j, `tmp\gallery\contents.json`, `["slide-0002.jpg","slide-0001.jpg","private1.jpg","../slide-0003.jpg"]`)
	j.end("Done")
	got := inspectJob(j)
	if len(got) != 1 || got[0].Index != j.path(`tmp\gallery\contents.json`) || !slices.Equal(got[0].Names, []string{"slide-0001.jpg", "slide-0002.jpg"}) {
		t.Fatal(got)
	}
	j.write(`tmp\gallery\contents.json`, "{}")
	if got := inspectJob(j); len(got) != 0 {
		t.Fatal("stale index", got)
	}
}

func TestReviewConcatParts(t *testing.T) {
	j := ago(t, 4, "Make a narrated slide show")
	code := `out = Path("scratch/clips")
part = out / f"page-{i:03d}.webm"
encode(["-f","rawvideo","-i","pipe:0",str(part)])
manifest = out / "sequence.ffconcat"
manifest.write_text("\n".join(f"file '{clip.name}'" for clip in clips))
encode(["-f","concat","-safe","0","-i",str(manifest),"-i",str(chapters),"show.webm"])`
	scriptAt(j, "scratch/assemble.py", code)
	j.tool("Write", map[string]any{"file_path": j.path("scratch/assemble.py"), "content": code})
	j.began = j.began.Add(21 * time.Second)
	j.run("python scratch/assemble.py")
	j.made(thing{"scratch/clips/page-001.webm", .1, 5}, thing{"scratch/clips/page-002.webm", .1, 7},
		thing{"scratch/clips/page-003.webm", .1, -3600}, thing{"scratch/clips/page-004.webm", .1, 8},
		thing{"scratch/clips/page-005.webm", .1, 8}, thing{"scratch/clips/page-006.webm", .1, 19},
		thing{"scratch/clips/other-001.webm", .1, 8})
	list := []byte("file 'page-001.webm'\nfile 'page-002.webm'\nfile 'page-003.webm'\nfile '../page-004.webm'\nfile 'page-006.webm'\nfile 'other-001.webm'\n")
	atTime(j, "scratch/clips/sequence.ffconcat", list, 12, 12)
	j.end("Done")
	got := inspectJob(j)
	if len(got) != 1 || got[0].Evidence != "concat" || got[0].Index != j.path("scratch/clips/sequence.ffconcat") ||
		!slices.Equal(got[0].Names, []string{"page-001.webm", "page-002.webm"}) {
		t.Fatal(got)
	}
	atTime(j, "scratch/clips/sequence.ffconcat", list, 12, 1200)
	if got := inspectJob(j); len(got) != 0 {
		t.Fatal("rewritten manifest", got)
	}
}

func TestReviewImportedConcatDirectory(t *testing.T) {
	for _, child := range []string{"", "pieces"} {
		t.Run("folder="+child, func(t *testing.T) {
			j := ago(t, 3, "Make a slideshow")
			dir := "tmp/"
			config := `dest = Path(__file__).resolve().parent`
			if child != "" {
				dir += child + "/"
				config += ` / "` + child + `"`
			}
			scriptAt(j, "tmp/layout.py", config)
			j.tool("Write", map[string]any{"file_path": j.path("tmp/layout.py"), "content": config})
			code := `from layout import dest, height
part = dest / f"{i:02}.mp4"
encode(["-f","rawvideo","-i","pipe:0",str(part)])
listing = dest / "concat.txt"
listing.write_text("".join(f"file '{item}'\n" for item in clips))
encode(["-f","concat","-i",str(listing),"demo.mp4"])`
			scriptAt(j, "tmp/merge.py", code)
			j.tool("Write", map[string]any{"file_path": j.path("tmp/merge.py"), "content": code})
			j.began = j.began.Add(21 * time.Second)
			j.run("python tmp/merge.py")
			for _, d := range []string{dir, "tmp/unrelated/"} {
				j.made(thing{d + "01.mp4", .01, 5}, thing{d + "02.mp4", .02, 8})
				atTime(j, d+"concat.txt", []byte("file '01.mp4'\nfile '02.mp4'\n"), 9, 9)
			}
			j.end("Done")
			if got := inspectJob(j); len(got) != 1 || got[0].Index != j.path(dir+"concat.txt") {
				t.Fatal(got)
			}
			j.write("tmp/layout.py", config)
			if got := inspectJob(j); len(got) != 0 {
				t.Fatal("module changed since the run", got)
			}
		})
	}
}
