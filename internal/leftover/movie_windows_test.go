package leftover

import (
	"bytes"
	"encoding/binary"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

func atom(kind string, data ...[]byte) []byte {
	b := append(make([]byte, 4), kind...)
	for _, part := range data {
		b = append(b, part...)
	}
	binary.BigEndian.PutUint32(b, uint32(len(b)))
	return b
}

func track(kind string, frames int) []byte {
	h := atom("hdlr", make([]byte, 8), []byte(kind))
	sizes := make([]byte, 12+4*frames)
	binary.BigEndian.PutUint32(sizes[8:], uint32(frames))
	return atom("trak", atom("mdia", h, atom("minf", atom("stbl", atom("stsz", sizes)))))
}

func TestMovieVideoTrack(t *testing.T) {
	video, audio := track("vide", 31), track("soun", 75)
	movie := append(atom("mdat", track("vide", 99)), atom("moov", audio, video)...)
	if n := movieFrames(bytes.NewReader(movie), int64(len(movie))); n != 31 {
		t.Fatal("not the video track", n)
	}
	for _, b := range [][]byte{movie[:len(movie)-1], atom("moov", audio), atom("moov", video, video),
		atom("moov", video, []byte{0}), {0, 0, 0, 1, 'm', 'o', 'o', 'v', 255, 255, 255, 255, 255, 255, 255, 255}} {
		if n := movieFrames(bytes.NewReader(b), int64(len(b))); n != 0 {
			t.Fatal("invalid or ambiguous movie", n)
		}
	}
}

func atTime(j *job, name string, b []byte, born, written int) {
	j.t.Helper()
	testenv.Aged(j.t, j.path(name), int64(len(b)), j.began.Add(time.Duration(born)*time.Second))
	if err := os.WriteFile(j.path(name), b, 0600); err != nil {
		j.t.Fatal(err)
	}
	when := j.began.Add(time.Duration(written) * time.Second)
	if err := os.Chtimes(j.path(name), when, when); err != nil {
		j.t.Fatal(err)
	}
}

func TestReviewRecordingHistory(t *testing.T) {
	for _, mode := range []string{"anchored", "no current examples", "failed rerun", "different launcher"} {
		t.Run(mode, func(t *testing.T) {
			j := ago(t, 4, "Capture the experiment")
			atTime(j, "tmp/make.py", []byte(`capture_video(Path("tmp/output"))`), 0, 60)
			atTime(j, "tmp/other.py", []byte("print(1)"), 0, 0)
			j.run("python tmp/make.py")
			j.end("First pass complete")
			video := atom("moov", track("vide", 15))
			log := []byte(`{"frames":15}`)
			pair := func(stem string, born, write int, meta []byte) {
				atTime(j, "tmp/output/"+stem+".mp4", video, born, write)
				atTime(j, "tmp/output/"+stem+".json", meta, born+1, write)
			}
			pair("demo01", 4, 6, log)
			pair("demo02", 8, 12, []byte(`{"frame_count":15}`))
			pair("demo03", 13, 105, log)
			pair("demo04", 14, 16, []byte(`{"frames":16}`))
			pair("demo05", 15, 17, []byte(`{"frames":15,"frame_count":14}`))
			pair("demo06", 16, 205, log)
			pair("demo07", 17, 19, log)
			atTime(j, "tmp/output/demo07.json", log, 18, 108)
			if mode != "no current examples" {
				pair("demo08", 110, 111, log)
				pair("demo09", 112, 113, log)
			}
			j.began = j.began.Add(100 * time.Second)
			j.ask("Capture more clips")
			if mode == "different launcher" {
				j.run("python tmp/other.py")
			} else {
				j.run("python tmp/make.py")
			}
			if mode == "failed rerun" {
				j.lines[len(j.lines)-1] = strings.Replace(j.lines[len(j.lines)-1], `"tool_use_id"`, `"is_error":true,"tool_use_id"`, 1)
			}
			j.end("Finished")
			got := inspectJob(j)
			if mode == "anchored" {
				if len(got) != 2 || got[0].Evidence != "history" || !slices.Equal(got[0].Names, []string{"demo01.mp4", "demo02.mp4", "demo03.mp4"}) ||
					!slices.Equal(got[1].Names, []string{"demo08.mp4", "demo09.mp4"}) {
					t.Fatal(got)
				}
			} else if len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestReviewTaskRecordings(t *testing.T) {
	for _, mode := range []string{"activity", "check", "missing trace", "other session", "failed", "aborted", "multiple", "no script write", "delivered", "unconfirmed"} {
		t.Run(mode, func(t *testing.T) {
			j := newJob(t, "codex")
			j.began, j.lines = time.Now().Add(-4*24*time.Hour), nil
			j.ask("Prepare a comparison")
			code := `out = Path("scratch/renders")
stem = out / f'pass-{seq:02d}-{lens}'
camera.record(stem.with_suffix(".mov"))
stem.with_suffix(".json").write_text(json.dumps(meta))`
			if mode == "check" || mode == "missing trace" {
				code = `out = Path("scratch/renders")
track = json.loads((out / f'pass-{seq:02d}-{lens}_motion.json').read_text())
assert len(track) == meta["frame_count"]`
			}
			scriptAt(j, "scratch/session.py", code)
			line := func(at int, payload map[string]any) {
				j.line(time.Duration(at)*time.Second, map[string]any{"type": "response_item", "payload": payload})
			}
			if mode != "no script write" {
				line(1, map[string]any{"type": "custom_tool_call", "name": "apply_patch", "input": "*** Add File: scratch/session.py\n+" + code})
			}
			call := func(at int, id, input, result string) {
				line(at, map[string]any{"type": "custom_tool_call", "name": "exec", "call_id": id, "input": input})
				line(at+1, map[string]any{"type": "custom_tool_call_output", "call_id": id, "output": []any{
					map[string]string{"type": "input_text", "text": "Results:"}, map[string]string{"type": "input_text", "text": result},
				}})
			}
			cmd := `text(await tools.exec_command({cmd:"python scratch/session.py scratch/renders"}))`
			if mode == "multiple" {
				cmd += ";" + cmd
			}
			call(2, "run", cmd, `{"chunk_id":"a","session_id":123,"output":""}`)
			for _, name := range []string{"pass-01-long", "pass-02-wide", "family01", "pass-03-other"} {
				stem := "scratch/renders/" + name
				atTime(j, stem+".mov", atom("moov", track("vide", 12)), 6, 12)
				log := `{"frame_count":12}`
				if name == "pass-03-other" {
					log = `{"frame_count":17}`
				}
				atTime(j, stem+".json", []byte(log), 12, 12)
				if mode == "check" || mode == "missing trace" && name == "pass-01-long" {
					atTime(j, stem+"_motion.json", []byte(`[1,2]`), 12, 12)
				}
			}
			poll := `text(await tools.write_stdin({session_id:123,chars:"",yield_time_ms:1000}));`
			if mode == "other session" {
				poll = strings.Replace(poll, "123", "456", 1)
			}
			result := `{"chunk_id":"b","exit_code":0,"output":""}`
			if mode == "failed" {
				result = `{"chunk_id":"b","exit_code":1,"output":"Process exited with code 0"}`
			}
			if mode != "unconfirmed" {
				call(18, "poll", poll, result)
			}
			switch mode {
			case "delivered":
				j.end("Your movie is `scratch/renders/pass-01-long.mov`.")
			case "aborted":
				j.line(22*time.Second, map[string]any{"type": "event_msg", "payload": map[string]any{"type": "turn_aborted"}})
			default:
				j.end("Comparison finished")
			}
			got := inspectJob(j)
			if mode == "check" || mode == "activity" {
				if len(got) != 1 || got[0].Evidence != mode || got[0].Sidecars != 2 ||
					!slices.Equal(got[0].Names, []string{"pass-01-long.mov", "pass-02-wide.mov"}) {
					t.Fatal(got)
				}
			} else if len(got) != 0 {
				t.Fatal(mode, got)
			}
		})
	}
}
