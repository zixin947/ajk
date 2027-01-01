package leftover

import (
	"context"
	"os"
	"testing"
	"time"
)

func lookedNode(t *testing.T, j *job, rel string) *node {
	t.Helper()
	v, err := Look(context.Background(), []string{j.root}, j.sessions())
	if err != nil {
		t.Fatal(err)
	}
	s := v.scene(j.root)
	if s == nil {
		t.Fatal("project scene missing")
	}
	return (&woods{trees: []*tree{s.tree}}).at(j.path(rel))
}

func TestInputsAreNotOutputs(t *testing.T) {
	const download = `curl -L https://example.org/sdk.zip -o temp/sdk.zip`
	for _, c := range []struct{ name, command, other string }{
		{"input", "python inspect.py --input temp/contract.zip", `temp\contract.zip`},
		{"positional input", "python inspect.py temp/contract.zip", `temp\contract.zip`},
		{"source archive", "tar -xf temp/contract.zip -C elsewhere", `temp\contract.zip`},
		{"image input", "ffmpeg -i temp/scan.tif final/a.png", `temp\scan.tif`},
		{"non-number", "ffmpeg -i a.mp4 temp/frame_%04d.png", `temp\frame_family.png`},
		{"short number", "ffmpeg -i a.mp4 temp/frame_%04d.png", `temp\frame_1.png`},
		{"subfolder", "python capture.py --out temp/shots", `temp\shots\family.jpg`},
		{"quoted", `python inspect.py --input "temp/June report.zip"`, `temp\June report.zip`},
		{"curl help is not an output", "curl --help all -o temp/contract.zip", `temp\contract.zip`},
		{"curl version is not an output", "curl --version -o temp/contract.zip", `temp\contract.zip`},
		{"read a program", `python inspect.py --input temp/setup.exe`, `temp\setup.exe`},
		{"read a recording", `ffmpeg -i temp/meeting.mp4 final/video.mp4`, `temp\meeting.mp4`},
		{"nested input", `python inspect.py --input temp/cache/users.json`, `temp\cache\users.json`},
		{"other file", `python inspect.py --input temp/cache/design.dwg`, `temp\cache\design.dwg`},
		{"unknown flag", `python inspect.py -o temp/contract.zip`, `temp\contract.zip`},
		{"quoted flag", `echo "curl -o temp/contract.zip"`, `temp\contract.zip`},
		{"not a destination", `curl -O temp/contract.zip`, `temp\contract.zip`},
		{"skipped command", `true || curl -o temp/contract.zip https://example.org/a`, `temp\contract.zip`},
		{"reported failure", `curl -o temp/contract.zip https://example.org/a || true`, `temp\contract.zip`},
		{"extract does not create source", `tar -xf temp/files/contract.zip -C temp/files`, `temp\files\contract.zip`},
		{"log", "npm test", `temp\audit.log`},
	} {
		t.Run(c.name, func(t *testing.T) {
			j := ago(t, 2, "做一个片头")
			j.run(download + "; " + c.command)
			j.made(thing{`temp\sdk.zip`, 40, 5}, thing{c.other, 0.1, 7}, thing{`final\a.mp4`, 30, 18})
			j.end("成片在 final/a.mp4。")
			j.expect(j.find(0, nil), `temp\sdk.zip`)
		})
	}
	t.Run("marker", func(t *testing.T) {
		j := ago(t, 2, "做一个片头")
		j.run(download)
		j.made(thing{`temp\sdk.zip`, 40, 5}, thing{`temp\pending.flag`, 0, 7})
		j.end("好了。")
		j.expect(j.find(0, nil), `temp\sdk.zip`)
	})
}

func TestUnanalysedConditionalCannotClaimARelativeOutput(t *testing.T) {
	j := ago(t, 2, "做一个片头")
	j.run(`cd temp; if true; then cd sdk; fi; curl -L https://example.org/contract.zip -o contract.zip`)
	j.made(thing{`temp\contract.zip`, 40, 7})
	j.end("濂戒簡銆?")
	if n := lookedNode(t, j, `temp\contract.zip`); n == nil || len(n.outputs) != 0 {
		t.Fatal("relative output after unknown control flow was attributed to the old directory", n)
	}
}

func TestTarToStdoutDoesNotClaimFilesInItsDirectory(t *testing.T) {
	for _, flag := range []string{"-O", "--to-stdout"} {
		t.Run(flag, func(t *testing.T) {
			j := ago(t, 2, "做一个片头")
			j.run(`curl -L https://example.org/sdk.zip -o temp/sdk.zip; tar -xf temp/sdk.zip ` + flag + ` -C temp/photos`)
			j.made(thing{`temp\sdk.zip`, 40, 5}, thing{`temp\photos\photo.jpg`, 40, 7})
			j.end("濂戒簡銆?")
			if n := lookedNode(t, j, `temp\photos`); n == nil || len(n.outputs) != 0 {
				t.Fatal("tar stdout was attributed as an unpack destination", n)
			}
		})
	}
}

func TestMissingOrFailedResult(t *testing.T) {
	for _, output := range []string{"", `{"metadata":{"exit_code":1}}`, "Exit code: 1\nOutput:\n", "rejected by user"} {
		t.Run(output, func(t *testing.T) {
			j := newJob(t, "codex")
			j.run("curl https://example.org/sdk.zip -o temp/sdk.zip")
			j.lines = j.lines[:len(j.lines)-1]
			if output != "" {
				j.line(20*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{
					"type": "function_call_output", "call_id": "c1", "output": output,
				}})
			}
			j.tool("write_stdin", map[string]any{"session_id": 1})
			j.put(`temp\sdk.zip`, 40)
			j.end("没有下载成功。")
			j.expect(j.find(old, nil))
		})
	}
}

func TestFailedDownloadIsNoEvidence(t *testing.T) {
	for _, agent := range []string{"claudecode", "codex", "dsh"} {
		t.Run(agent, func(t *testing.T) {
			j := newJob(t, agent)
			j.run("curl -L https://example.org/sdk.zip -o temp/sdk.zip")
			j.lines = j.lines[:len(j.lines)-1]
			switch agent {
			case "claudecode":
				j.line(20*time.Second, map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{
					"type": "tool_result", "tool_use_id": "c1", "is_error": true, "content": "curl: (6) Could not resolve host",
				}}}})
			case "codex":
				j.line(20*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{
					"type": "function_call_output", "call_id": "c1", "output": "Process exited with code 6\nOutput:\ncurl failed",
				}})
			case "dsh":
				j.line(20*time.Second, dshLine("tool/result", map[string]any{"message": map[string]any{"toolCallId": "c1", "isError": true}}))
			}
			j.put(`temp\sdk.zip`, 40)
			j.end("网络不通")
			j.expect(j.find(old, nil))
		})
	}
}

func TestInstallationDoesNotExplainAnExport(t *testing.T) {
	for _, prefix := range []string{"", "pip install psycopg2 && ", "npm install x; ", "pip install x\n"} {
		t.Run(prefix, func(t *testing.T) {
			j := ago(t, 2, "做一份报告")
			j.run(prefix + "python dump.py --out dumps/users.csv")
			j.made(thing{`dumps\users.csv`, 40, 5}, thing{`final\a.pdf`, 30, 18})
			j.end("报告在 final/a.pdf。")
			j.expect(j.find(0, nil))
		})
	}
}

func TestUnrelatedRunIsNoEvidenceOfARewrite(t *testing.T) {
	j := ago(t, 5, "做一个片头")
	j.run("curl -L https://example.org/sdk.zip -o temp/sdk.zip")
	j.made(thing{`temp\sdk.zip`, 40, 5})
	j.end("好了。")
	j.began = j.began.Add(24 * time.Hour)
	j.ask("跑测试")
	j.run("npm test")
	changed := j.began.Add(10 * time.Second)
	if err := os.Chtimes(j.path(`temp\sdk.zip`), changed, changed); err != nil {
		t.Fatal(err)
	}
	j.end("测试通过。")
	j.expect(j.find(0, nil))
}

func TestFolderNamesAreNotOutputEvidence(t *testing.T) {
	for _, command := range []string{"npm test", "dotnet build -c Debug"} {
		t.Run(command, func(t *testing.T) {
			j := newJob(t, "claudecode")
			j.run(command)
			j.lines = j.lines[:len(j.lines)-1]
			j.put(`obj\Debug\app.pdb`, 40)
			j.end("没有结果。")
			j.expect(j.find(old, nil))
		})
	}
	for _, name := range []string{`family01.jpg`, `family01.mp4`, `design.dwg`, `notes.txt`, `setup.exe`} {
		t.Run(name, func(t *testing.T) {
			j := filmJob(t, 9)
			j.made(thing{`temp\takes\` + name, 0.2, 8})
			if name == "family01.jpg" || name == "family01.mp4" {
				j.made(thing{`temp\takes\family02` + name[8:], 0.2, 9})
			}
			j.end(handedOver)
			j.expect(j.find(0, nil))
		})
	}
}
