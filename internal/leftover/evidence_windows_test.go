package leftover

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReviewTraceStructures(t *testing.T) {
	j := ago(t, 5, "Measure a simulation")
	for name, data := range map[string]string{
		"runs/events.jsonl": strings.Repeat(`{"timestamp":1500,"event":"private-data"}`+"\n", 3),
		"runs/times.csv":    "frame,time_ms,delta\n1,0,3\n2,11,8\n3,22,1\n",
		"runs/app.log":      strings.Repeat("2026-01-01 01:02:03 [INFO] sample\n", 3),
		"runs/prices.csv":   "id,date,price\n1,May,5\n2,May,7\n3,July,9\n",
		"runs/broken.jsonl": "{\"time\":0,\"event\":1}\ninvalid\n",
		"runs/original.csv": "seq,event\n1,start\n2,run\n3,end\n",
	} {
		born := 5
		if name == "runs/original.csv" {
			born = -600
		}
		atTime(j, name, []byte(data), born, born)
	}
	j.run("python analyze.py runs/events.jsonl runs/times.csv runs/app.log runs/prices.csv runs/broken.jsonl runs/original.csv")
	j.end("Measurements complete")
	got := inspectJob(j)
	if len(got) != 1 || got[0].Kind != "logs" || got[0].Evidence != "trace" || !slices.Equal(got[0].Names, []string{"app.log", "events.jsonl", "times.csv"}) {
		t.Fatal(got)
	}
	b, _ := json.Marshal(got)
	if strings.Contains(string(b), "private-data") {
		t.Fatal("log content in review")
	}
}

func TestReviewCaptureProtection(t *testing.T) {
	for _, mode := range []string{"parent", "individual", "marker", "root marker", "aborted", "not a capture", "failed"} {
		t.Run(mode, func(t *testing.T) {
			j := ago(t, 4, "Document the install steps")
			for _, name := range []string{"01-login.png", "02-upload.png", "03-done.png", "other.png"} {
				atTime(j, "walkthrough/"+name, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR12345678"), 8, 9)
			}
			cmd := "pwsh -File capture.ps1 walkthrough/01-login.png walkthrough/02-upload.png walkthrough/03-done.png"
			if mode == "not a capture" {
				cmd = strings.Replace(cmd, "capture.ps1", "resize.ps1 screenshot-5.png", 1)
			}
			j.run(cmd)
			if mode == "failed" {
				j.lines[len(j.lines)-1] = strings.Replace(j.lines[len(j.lines)-1], `"tool_use_id"`, `"is_error":true,"tool_use_id"`, 1)
			}
			switch mode {
			case "parent":
				j.end("Keep the folder `walkthrough` and everything in it.")
			case "individual":
				j.end("Keep `walkthrough/02-upload.png`.")
			case "marker":
				j.write("walkthrough/DO_NOT_DELETE.txt", "keep")
				j.end("Done")
			case "root marker":
				j.write("DO_NOT_DELETE.txt", "keep")
				j.end("Done")
			case "aborted":
			default:
				j.end("Done")
			}
			got := inspectJob(j)
			switch mode {
			case "parent":
				if len(got) != 1 || got[0].Protection != "ancestor" || got[0].Kind != "screens" || len(got[0].Names) != 3 {
					t.Fatal(got)
				}
			case "individual":
				if len(got) != 1 || got[0].Protection != "" || !slices.Equal(got[0].Names, []string{"01-login.png", "03-done.png"}) {
					t.Fatal(got)
				}
			default:
				if len(got) != 0 {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestReviewTraceReadInAnotherTask(t *testing.T) {
	for _, mode := range []string{"same folder", "bare word", "other folder", "late read", "unfinished"} {
		t.Run(mode, func(t *testing.T) {
			j := ago(t, 7, "Collect measurements")
			atTime(j, "runs/trace.tsv", []byte("step\tevent\n1\tstart\n2\twork\n3\tend\n"), 5, 9)
			switch mode {
			case "other folder":
				j.run("python collect.py ./other")
			case "bare word":
				j.run("python collect.py runs")
			default:
				j.run("python collect.py ./runs")
			}
			if mode != "unfinished" {
				j.end("Collected")
			}
			j.began = j.began.Add(time.Hour)
			if mode == "late read" {
				j.began = j.began.Add(24 * time.Hour)
			}
			j.ask("Summarize measurements")
			j.run("python summarize.py runs/trace.tsv")
			j.end("Done")
			got := inspectJob(j)
			if mode == "same folder" {
				if len(got) != 1 || got[0].Kind != "logs" || !got[0].At.Before(j.began) {
					t.Fatal(got)
				}
			} else if len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestReviewSingleTaskScript(t *testing.T) {
	for _, folder := range []string{"tools", "src", "backups/tools", "experiments"} {
		t.Run(folder, func(t *testing.T) {
			j := ago(t, 12, "Investigate anomalies")
			name := folder + "/histogram.py"
			scriptAt(j, name, "print(42)")
			j.line(0, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"content": []any{
				map[string]any{"type": "tool_use", "name": "Write", "input": map[string]any{"file_path": j.path(name), "content": "print(42)"}}}}})
			j.run("python " + name)
			j.end("Done")
			if folder == "experiments" {
				j.write("main.py", "from experiments.histogram import plot")
			}
			got := inspectJob(j)
			if folder == "tools" {
				if len(got) != 1 || got[0].Evidence != "singleTask" || got[0].Path != j.path(name) {
					t.Fatal(got)
				}
			} else if len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestReviewTaskImageCopies(t *testing.T) {
	for _, mode := range []string{"copies", "mixed", "hard link", "skip", "unrelated", "incomplete", "backup", "protected"} {
		t.Run(mode, func(t *testing.T) {
			j := ago(t, 5, "Prepare the catalog")
			png := "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR12345678"
			dir := "tmp/batch"
			if mode == "backup" {
				dir = "backups/tmp/batch"
			}
			for _, name := range []string{"one", "two", "three"} {
				data := png + name
				if name == "two" {
					data = "#?RADIANCE\r\nFORMAT=32-bit_rle_rgbe\r\n"
				}
				tmp := dir + "/materials/" + name + ".png"
				if mode == "mixed" && name == "two" {
					tmp = dir + "/previews/two.png"
				}
				atTime(j, tmp, []byte(data), 6, 7)
				if name == "three" {
					data = png + "other"
				}
				ref := "assets/" + name + ".png"
				if mode == "hard link" && name == "two" {
					if err := os.Link(j.path(tmp), j.path(ref)); err != nil {
						t.Fatal(err)
					}
				} else {
					atTime(j, ref, []byte(data), -100, -100)
				}
			}
			if mode == "unrelated" {
				j.run("python catalog.py")
			} else {
				j.run("python catalog.py " + dir)
			}
			if mode == "protected" {
				j.end("Keep `tmp/batch/materials/one.png`.")
			} else if mode != "incomplete" {
				j.end("Finished")
			}
			var got []Review
			if mode == "skip" {
				v, err := Look(t.Context(), []string{j.root}, j.sessions())
				if err != nil {
					t.Fatal(err)
				}
				got = v.Reviews(t.Context(), j.root, func(p string) bool { return p == j.path("assets/one.png") })
			} else {
				got = inspectJob(j)
			}
			if mode == "copies" {
				if len(got) != 1 || got[0].Evidence != "imageCopy" || got[0].Path != j.path(dir) || !slices.Equal(got[0].Names, []string{filepath.Join("materials", "one.png"), filepath.Join("materials", "two.png")}) {
					t.Fatal(got)
				}
			} else if mode == "mixed" {
				want := map[string]string{`materials\one.png`: "source", `previews\two.png`: ""}
				for _, g := range got {
					if len(g.Names) != 1 || g.Evidence != "imageCopy" {
						t.Fatal(got)
					}
					name := g.Names[0]
					if protection, ok := want[name]; !ok || g.Protection != protection {
						t.Fatal(got)
					}
					delete(want, name)
				}
				if len(want) != 0 {
					t.Fatal("missing copies", want)
				}
			} else if len(got) > 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestReviewCompoundPatch(t *testing.T) {
	for _, mode := range []string{"written", "imported", "failed", "edited", "used later", "branch", "comment", "computed", "update"} {
		t.Run(mode, func(t *testing.T) {
			j := newJob(t, "codex")
			j.began, j.lines = time.Now().Add(-12*24*time.Hour), nil
			j.ask("Prepare a chart")
			scriptAt(j, "tmp/legend.py", "print(12)")
			input := `text(await tools.apply_patch("*** Begin Patch\n*** Add File: tmp/legend.py\n+print(12)\n*** End Patch")); text(await tools.exec_command({cmd:"python tmp/legend.py"}))`
			result := `{"chunk_id":"a","exit_code":0,"output":"12"}`
			switch mode {
			case "imported":
				j.write("entry.py", "from tmp.legend import draw")
			case "failed":
				result = `{"chunk_id":"a","exit_code":1,"output":""}`
			case "edited":
				atTime(j, "tmp/legend.py", []byte("print(23)"), 0, 800)
			case "branch":
				input = "if (false) " + input
			case "comment":
				input = "/* " + strings.Replace(input, "; ", "; */ ", 1)
			case "computed":
				input = strings.Replace(input, `Patch"`, `Patch" + other`, 1)
			case "update":
				input = strings.Replace(input, "Add File", "Update File", 1)
			}
			j.line(time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "custom_tool_call", "name": "exec", "call_id": "run", "input": input}})
			j.line(8*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "custom_tool_call_output", "call_id": "run", "output": []any{map[string]string{"type": "input_text", "text": result}}}})
			j.end("Ready")
			if mode == "used later" {
				j.began = j.began.Add(24 * time.Hour)
				j.ask("New chart")
				j.run("python tmp/legend.py")
				j.end("Done")
			}
			got := inspectJob(j)
			if mode == "written" {
				if len(got) != 1 || got[0].Evidence != "authored" || got[0].Kind != "script" {
					t.Fatal(got)
				}
			} else if len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}
