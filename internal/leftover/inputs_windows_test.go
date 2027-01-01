package leftover

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReviewListedInputs(t *testing.T) {
	for _, mode := range []string{"listed", "failed", "aborted", "no write", "no directory", "changed list", "duplicate", "outside", "missing", "delivered", "wrong frames", "out of sync", "protected log"} {
		t.Run(mode, func(t *testing.T) {
			j := ago(t, 4, "Prepare laboratory footage")
			const dir = "scratch/samples/"
			const code = `out = Path("scratch/samples")
capture_video(out)
out.with_suffix(".json").write_text(json.dumps(info))`
			scriptAt(j, "scratch/capture.py", code)
			if mode != "no write" {
				j.tool("Write", map[string]any{"file_path": j.path("scratch/capture.py"), "content": code})
			}
			j.began = j.began.Add(21 * time.Second)
			cmd := "python scratch/capture.py"
			if mode != "no directory" {
				cmd += " scratch/samples"
			}
			j.run(cmd)
			if mode == "failed" {
				j.lines[len(j.lines)-1] = strings.Replace(j.lines[len(j.lines)-1], `"tool_use_id"`, `"is_error":true,"tool_use_id"`, 1)
			}
			// A detached recorder and a later assembly step, outside the
			// literal invocation, inside the task.
			for _, stem := range []string{"set7-east", "set7-west", "set7-extra", "set71-other"} {
				atTime(j, dir+stem+".mov", atom("moov", track("vide", 12)), 26, 28)
				log, when := `{"frames":12}`, 28
				if stem == "set7-west" {
					if mode == "wrong frames" {
						log = `{"frames":13}`
					}
					if mode == "out of sync" {
						when = 36
					}
				}
				atTime(j, dir+stem+".json", []byte(log), when, when)
			}
			list := "\uFEFFfile 'set7-east.mov'\r\nfile 'set7-west.mov'\r\nfile 'set71-other.mov'\r\n"
			when := 43
			switch mode {
			case "duplicate":
				list += "file 'SET7-east.mov'\n"
			case "outside":
				list += "file '../outside.mov'\n"
			case "missing":
				list += "file 'set7-absent.mov'\n"
			case "changed list":
				when = 3600
			}
			atTime(j, dir+"set7.ffconcat", []byte(list), 40, when)
			j.began = j.began.Add(40 * time.Second)
			switch mode {
			case "aborted":
			case "delivered":
				j.end("Your movie is `scratch/samples/set7-east.mov`.")
			case "protected log":
				j.end("Keep scratch/samples/set7-west.json")
			default:
				j.end("Complete")
			}
			got := inspectJob(j)
			if mode == "listed" {
				if len(got) != 1 || got[0].Evidence != "inputs" || !got[0].Referenced || got[0].Sidecars != 2 ||
					got[0].Index != j.path(dir+"set7.ffconcat") || !slices.Equal(got[0].Names, []string{"set7-east.mov", "set7-west.mov"}) {
					t.Fatal(got)
				}
			} else if len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestReviewExistingRecordingFolder(t *testing.T) {
	for _, mode := range []string{"paired", "one anchor", "different task"} {
		t.Run(mode, func(t *testing.T) {
			j := ago(t, 4, "Capture a series")
			const dir = "tmp/series/"
			atTime(j, dir+"other.bin", []byte{1}, -3600, -3600)
			scriptAt(j, "tmp/lens.py", `capture_video(Path("tmp/series"))`)
			j.run("python tmp/lens.py")
			for i, stem := range []string{"clip9-1", "clip9-2", "clip9-3", "clip9-4"} {
				at := 5 + 3*i
				if i >= 2 {
					at += 20
				}
				atTime(j, dir+stem+".mp4", atom("moov", track("vide", 5)), at, at+1)
				atTime(j, dir+stem+".json", []byte(`{"frames":5}`), at+1, at+1)
			}
			list := "file 'clip9-1.mp4'\nfile 'clip9-3.mp4'\nfile 'clip9-4.mp4'\n"
			if mode != "one anchor" {
				list += "file 'clip9-2.mp4'\n"
			}
			atTime(j, dir+"clip9.txt", []byte(list), 42, 42)
			if mode == "different task" {
				j.end("Captured")
			}
			j.began = j.began.Add(30 * time.Second)
			if mode == "different task" {
				j.ask("Assemble")
			}
			j.end("Ready")
			var direct, inputs []string
			for _, row := range inspectJob(j) {
				if row.Evidence == "inputs" {
					inputs = append(inputs, row.Names...)
				} else {
					direct = append(direct, row.Names...)
				}
			}
			if !slices.Equal(direct, []string{"clip9-1.mp4", "clip9-2.mp4"}) ||
				mode == "paired" && !slices.Equal(inputs, []string{"clip9-3.mp4", "clip9-4.mp4"}) ||
				mode != "paired" && len(inputs) != 0 {
				t.Fatal(direct, inputs)
			}
		})
	}
}
