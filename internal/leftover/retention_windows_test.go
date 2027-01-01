package leftover

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func reviewProtected(r Review) bool {
	switch r.Protection {
	case "source", "retained", "ancestor", "reproduce":
		return true
	}
	return false
}

func reviewAt(reviews []Review, path, kind string) *Review {
	for i := range reviews {
		if strings.EqualFold(reviews[i].Path, path) && (kind == "" || reviews[i].Kind == kind) {
			return &reviews[i]
		}
	}
	return nil
}

func coversPath(leaf, target string) bool {
	leaf = strings.TrimRight(strings.ToLower(filepath.Clean(leaf)), `\`)
	target = strings.TrimRight(strings.ToLower(filepath.Clean(target)), `\`)
	return leaf == target || strings.HasPrefix(target, leaf+`\`)
}

// Original inputs and backup folders must never be treated as deletable film
// takes, while ordinary temporary takes of a finished film must still be found.
func TestRetentionOriginalAndBackupTakesNotCleanable(t *testing.T) {
	for name, c := range map[string]struct {
		dir  string
		want bool
	}{
		"disposable takes":      {`temp\takes`, true},
		"originals under temp":  {`temp\originals`, false},
		"backup under temp":     {`temp\backup`, false},
		"temp inside backups":   {`backups\temp\takes`, false},
		"chinese raw materials": {`temp\原素材`, false},
	} {
		t.Run(name, func(t *testing.T) {
			j := ago(t, 6, "录一段演示视频")
			dirSlash := filepath.ToSlash(c.dir)
			parent := filepath.Dir(c.dir)
			recorder := filepath.Join(parent, "record.py")
			run := "python " + filepath.ToSlash(recorder) + "; "
			for i := range 6 {
				j.made(
					thing{fmt.Sprintf(`%s\%02d.mp4`, c.dir, i+1), 20, 3 + i},
					thing{fmt.Sprintf(`%s\%02d.json`, c.dir, i+1), 0.002, 3 + i},
				)
				run += fmt.Sprintf("ffmpeg -f gdigrab -i desktop %s/%02d.mp4; ", dirSlash, i+1)
			}
			j.run(run + "ffmpeg -f concat -i list.txt 成片/演示.mp4")
			j.made(thing{`成片\演示.mp4`, 30, 14}, thing{recorder, 0.002, 2})
			j.write(recorder, fmt.Sprintf("WORK = Path(__file__).parent / %q\n", filepath.Base(c.dir)))
			j.end(handedOver)

			leaves := j.find(0, nil)
			covered := slices.ContainsFunc(leaves, func(l Leaf) bool {
				return coversPath(l.Path, j.path(c.dir))
			})
			if covered != c.want {
				t.Fatalf("dir=%s: Find covered=%v, want %v (leaves=%+v)", c.dir, covered, c.want, leaves)
			}
		})
	}
}

// Media batches located under original/input/backup paths must neither enter
// Find() nor appear as unprotected temporary artifacts in Reviews(), while
// genuine intermediate frames and recordings remain detectable.
func TestRetentionReviewOriginalAndBackupMedia(t *testing.T) {
	t.Run("frames", func(t *testing.T) {
		for name, c := range map[string]struct {
			dir        string
			disposable bool
		}{
			"intermediate tiles": {`tmp\tiles`, true},
			"input frames":       {`tmp\inputs`, false},
			"backup temp tiles":  {`backups\tmp\tiles`, false},
		} {
			t.Run(name, func(t *testing.T) {
				j := ago(t, 12, "Prepare a weather report")
				dirSlash := filepath.ToSlash(c.dir)
				scriptAt(j, `tmp\plot.py`, fmt.Sprintf("out = Path(%q)\nfor i in range(4): fig.savefig(out / f\"tile_{i:04d}.png\")\n", dirSlash))
				j.run(`python tmp/plot.py`)
				j.made(
					thing{filepath.Join(c.dir, "tile_0001.png"), 0.01, 5},
					thing{filepath.Join(c.dir, "tile_0002.png"), 0.02, 6},
				)
				j.end("The report is ready.")

				got := inspectJob(j)
				hit := reviewAt(got, j.path(c.dir), "frames")
				if c.disposable {
					if hit == nil || hit.Protection != "" || !slices.Equal(hit.Names, []string{"tile_0001.png", "tile_0002.png"}) {
						t.Fatalf("expected unprotected intermediate frames review, got %+v", got)
					}
				} else if hit != nil && !reviewProtected(*hit) {
					t.Fatalf("original/backup frames reported without protection: %+v", *hit)
				}
			})
		}
	})

	t.Run("recordings", func(t *testing.T) {
		for name, c := range map[string]struct {
			dir        string
			disposable bool
		}{
			"intermediate clips": {`tmp\takes`, true},
			"original clips":     {`tmp\originals`, false},
		} {
			t.Run(name, func(t *testing.T) {
				j := ago(t, 12, "Prepare a demo video")
				dirSlash := filepath.ToSlash(c.dir)
				j.run(fmt.Sprintf("ffmpeg -f gdigrab -i desktop %s/clip01.mp4 && ffmpeg -f gdigrab -i desktop %s/clip02.mp4", dirSlash, dirSlash))
				j.made(
					thing{filepath.Join(c.dir, "clip01.mp4"), 0.1, 5},
					thing{filepath.Join(c.dir, "clip02.mp4"), 0.1, 6},
				)
				j.end("Done.")

				got := inspectJob(j)
				hit := reviewAt(got, j.path(c.dir), "recordings")
				if c.disposable {
					if hit == nil || hit.Protection != "" || !slices.Equal(hit.Names, []string{"clip01.mp4", "clip02.mp4"}) {
						t.Fatalf("expected unprotected intermediate recordings review, got %+v", got)
					}
				} else if hit != nil && !reviewProtected(*hit) {
					t.Fatalf("original recordings reported without protection: %+v", *hit)
				}
			})
		}
	})
}

// Scripts stored in backup paths or explicitly named as backups must not be
// flagged as disposable one-off scripts, while an ordinary one-off temp script
// must still be reported.
func TestRetentionBackupScriptsNotOneOff(t *testing.T) {
	for name, c := range map[string]struct {
		script     string
		disposable bool
	}{
		"one-off temp script": {`tmp\helper.py`, true},
		"backup ancestor":     {`backups\tmp\helper.py`, false},
		"backup subfolder":    {`tmp\backup\helper.py`, false},
		"backup file suffix":  {`tmp\helper_bak.py`, false},
	} {
		t.Run(name, func(t *testing.T) {
			j := ago(t, 12, "Summarize metrics")
			scriptAt(j, c.script, "print(1)\n")
			j.run("python " + filepath.ToSlash(c.script))
			j.end("Done.")

			got := inspectJob(j)
			hit := reviewAt(got, j.path(c.script), "script")
			if c.disposable {
				if hit == nil || hit.Protection != "" {
					t.Fatalf("expected unprotected one-off script review, got %+v", got)
				}
			} else if hit != nil && !reviewProtected(*hit) {
				t.Fatalf("backup script reported as unprotected one-off: %+v", *hit)
			}
		})
	}
}

// Scripts referenced by project configs, task manifests, or a chain from a
// permanent launcher must be recognized as retained dependencies, while an
// unreferenced one-off script in the same project is still detected.
func TestRetentionReusableScriptsByConfigAndManifest(t *testing.T) {
	for name, c := range map[string]struct {
		scripts  map[string]string
		runs     []string
		refs     map[string]string
		mustStay []string
	}{
		"package.json script": {
			scripts:  map[string]string{`tmp\export.js`: "console.log(1)\n"},
			runs:     []string{"node tmp/export.js"},
			refs:     map[string]string{"package.json": `{"name":"app","scripts":{"export":"node tmp/export.js"}}`},
			mustStay: []string{`tmp\export.js`},
		},
		"makefile target": {
			scripts:  map[string]string{`tmp\build_report.py`: "print(1)\n"},
			runs:     []string{"python tmp/build_report.py"},
			refs:     map[string]string{"Makefile": "report:\n\tpython tmp/build_report.py\n"},
			mustStay: []string{`tmp\build_report.py`},
		},
		"workflow yaml": {
			scripts:  map[string]string{`tmp\release.ps1`: "Write-Output 1\n"},
			runs:     []string{"pwsh -File tmp/release.ps1"},
			refs:     map[string]string{`.github\workflows\release.yml`: "jobs:\n  build:\n    steps:\n      - run: pwsh -File tmp/release.ps1\n"},
			mustStay: []string{`tmp\release.ps1`},
		},
		"manifest scripts and inputs": {
			scripts: map[string]string{`tmp\step.py`: "print(1)\n"},
			runs:    []string{"python tmp/step.py"},
			refs: map[string]string{
				`tmp\source.csv`: "k,v\na,1\n",
				"manifest.json":  `{"scripts":[{"path":"tmp/step.py"}],"inputs":["tmp/source.csv"]}`,
			},
			mustStay: []string{`tmp\step.py`, `tmp\source.csv`},
		},
		"transitive launcher chain": {
			scripts: map[string]string{
				`tmp\entry.ps1`: "python tmp/worker.py\n",
				`tmp\worker.py`: "print(1)\n",
			},
			runs:     []string{"pwsh -File tmp/entry.ps1", "python tmp/worker.py"},
			refs:     map[string]string{"run.cmd": "pwsh -File \"%~dp0tmp\\entry.ps1\"\r\n"},
			mustStay: []string{`tmp\entry.ps1`, `tmp\worker.py`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			j := ago(t, 12, "Set up project pipeline")
			scriptAt(j, `tmp\oneoff.py`, "print('once')\n")
			for p, body := range c.scripts {
				scriptAt(j, p, body)
			}
			for _, cmd := range c.runs {
				j.run(cmd)
			}
			j.run("python tmp/oneoff.py")
			for p, body := range c.refs {
				j.write(p, body)
			}
			j.end("Pipeline ready.")

			v, err := Look(t.Context(), []string{j.root}, j.sessions())
			if err != nil {
				t.Fatal(err)
			}
			if leaves, err := v.Find(t.Context(), j.root, nil); err != nil || len(leaves) != 0 {
				t.Fatalf("unexpected Find results: leaves=%+v err=%v", leaves, err)
			}
			reviews := v.Reviews(t.Context(), j.root, nil)
			for _, p := range c.mustStay {
				if !v.Stays(j.path(p)) {
					t.Errorf("%s should be retained (Stays=true)", p)
				}
				if hit := reviewAt(reviews, j.path(p), "script"); hit != nil && !reviewProtected(*hit) {
					t.Errorf("%s reported as unprotected one-off script: %+v", p, *hit)
				}
			}
			if v.Stays(j.path(`tmp\oneoff.py`)) {
				t.Errorf("unreferenced one-off script should not be marked Stays")
			}
			oneoff := reviewAt(reviews, j.path(`tmp\oneoff.py`), "script")
			if oneoff == nil || oneoff.Protection != "" {
				t.Fatalf("unreferenced one-off script must still be detected, got %+v", reviews)
			}
		})
	}
}

// Reusing a Python script in a later task via `python -m pkg.mod` must count
// as reuse so it is not flagged as a one-off script, while an un-reused
// sibling script from the same initial task is still detected.
func TestRetentionReusableScriptModuleInvocation(t *testing.T) {
	j := ago(t, 14, "Build report helpers")
	scriptAt(j, `tmp\render.py`, "print('render')\n")
	scriptAt(j, `tmp\oneoff.py`, "print('oneoff')\n")
	j.run("python tmp/render.py")
	j.run("python tmp/oneoff.py")
	j.end("Helpers ready.")

	j.began = j.began.Add(4 * 24 * time.Hour)
	j.ask("Re-run the renderer")
	j.run("python -m tmp.render")
	j.end("Rendered again.")

	got := inspectJob(j)
	if hit := reviewAt(got, j.path(`tmp\render.py`), "script"); hit != nil && !reviewProtected(*hit) {
		t.Errorf("reused module script tmp\\render.py reported as unprotected one-off: %+v", *hit)
	}
	if hit := reviewAt(got, j.path(`tmp\oneoff.py`), "script"); hit == nil || hit.Protection != "" {
		t.Fatalf("un-reused sibling tmp\\oneoff.py must still be detected, got %+v", got)
	}
}

// Mixing original clips and intermediate takes in one directory must prevent
// whole-folder cleanup while keeping separate intermediate review batches
// detectable; scripts whose names mention inputs/raw materials must not be
// mistaken for original media assets.
func TestRetentionMixedMediaAndScriptNames(t *testing.T) {
	t.Run("mixed folder blocks Find while sibling clean takes remain cleanable", func(t *testing.T) {
		j := ago(t, 6, "录一段演示视频")
		run := "python temp/process_inputs.py; "
		for i := range 6 {
			j.made(
				thing{fmt.Sprintf(`temp\mix\%02d.mp4`, i+1), 20, 3 + i},
				thing{fmt.Sprintf(`temp\takes\%02d.mp4`, i+1), 20, 3 + i},
			)
			run += fmt.Sprintf("ffmpeg -f gdigrab -i desktop temp/mix/%02d.mp4; ffmpeg -f gdigrab -i desktop temp/takes/%02d.mp4; ", i+1, i+1)
		}
		j.made(thing{`temp\mix\orig_01.mp4`, 20, 9}, thing{`成片\演示.mp4`, 30, 14}, thing{`temp\process_inputs.py`, 0.002, 2})
		j.run(run + "ffmpeg -f gdigrab -i desktop temp/mix/orig_01.mp4; ffmpeg -f concat -i list.txt 成片/演示.mp4")
		j.write(`temp\process_inputs.py`, "WORK = Path(__file__).parent / 'takes'\n")
		j.end(handedOver)

		leaves := j.find(0, nil)
		if slices.ContainsFunc(leaves, func(l Leaf) bool { return coversPath(l.Path, j.path(`temp\mix`)) }) {
			t.Fatalf("mixed folder temp\\mix containing orig_01.mp4 must not be cleanable: %+v", leaves)
		}
		if !slices.ContainsFunc(leaves, func(l Leaf) bool { return coversPath(l.Path, j.path(`temp\takes`)) }) {
			t.Fatalf("clean sibling temp\\takes should still be cleanable: %+v", leaves)
		}
	})

	t.Run("mixed folder review separates intermediate clips from originals", func(t *testing.T) {
		j := ago(t, 12, "Prepare a demo video")
		j.run("ffmpeg -f gdigrab -i desktop tmp/mix/clip01.mp4 && ffmpeg -f gdigrab -i desktop tmp/mix/clip02.mp4 && " +
			"ffmpeg -f gdigrab -i desktop tmp/mix/orig01.mp4 && ffmpeg -f gdigrab -i desktop tmp/mix/orig02.mp4")
		j.made(
			thing{`tmp\mix\clip01.mp4`, 0.1, 5},
			thing{`tmp\mix\clip02.mp4`, 0.1, 6},
			thing{`tmp\mix\orig01.mp4`, 0.1, 7},
			thing{`tmp\mix\orig02.mp4`, 0.1, 8},
		)
		j.end("Done.")

		got := inspectJob(j)
		var clipHit, origHit *Review
		for i := range got {
			if !strings.EqualFold(got[i].Path, j.path(`tmp\mix`)) || got[i].Kind != "recordings" {
				continue
			}
			if slices.Equal(got[i].Names, []string{"clip01.mp4", "clip02.mp4"}) {
				clipHit = &got[i]
			}
			if slices.Contains(got[i].Names, "orig01.mp4") || slices.Contains(got[i].Names, "orig02.mp4") {
				origHit = &got[i]
			}
		}
		if clipHit == nil || clipHit.Protection != "" {
			t.Fatalf("expected unprotected intermediate clip batch in mixed folder, got %+v", got)
		}
		if origHit != nil && !reviewProtected(*origHit) {
			t.Fatalf("original clips in mixed folder reported without protection: %+v", *origHit)
		}
	})

	t.Run("input-named scripts are not treated as original assets", func(t *testing.T) {
		j := ago(t, 12, "Process input frames")
		scriptAt(j, `tmp\process_inputs.py`, "out = Path('tmp/tiles')\nfor i in range(4): fig.savefig(out / f\"tile_{i:04d}.png\")\n")
		scriptAt(j, `tmp\提取原片.py`, "print('extract')\n")
		scriptAt(j, `tmp\helper_bak.py`, "print('backup')\n")
		j.run("python tmp/process_inputs.py")
		j.made(thing{`tmp\tiles\tile_0001.png`, 0.01, 5}, thing{`tmp\tiles\tile_0002.png`, 0.02, 6})
		j.run("python tmp/提取原片.py")
		j.run("python tmp/helper_bak.py")
		j.end("Done.")

		got := inspectJob(j)
		for _, script := range []string{`tmp\process_inputs.py`, `tmp\提取原片.py`} {
			if hit := reviewAt(got, j.path(script), "script"); hit == nil || hit.Protection != "" {
				t.Errorf("%s should still be reported as unprotected one-off script, got %+v", script, got)
			}
		}
		if hit := reviewAt(got, j.path(`tmp\tiles`), "frames"); hit == nil || hit.Protection != "" {
			t.Errorf("frames produced by process_inputs.py should remain unprotected, got %+v", got)
		}
		if hit := reviewAt(got, j.path(`tmp\helper_bak.py`), "script"); hit != nil && !reviewProtected(*hit) {
			t.Errorf("backup script tmp\\helper_bak.py reported without protection: %+v", *hit)
		}
	})
}

// Script launcher cycles anchored by permanent configs must terminate and
// retain the cycle without shielding unreferenced siblings, while scratch-only
// cycles must not self-retain; config-referenced .cjs/.go helpers should stay.
func TestRetentionLauncherCyclesAndConfigs(t *testing.T) {
	t.Run("anchored cycle via config", func(t *testing.T) {
		j := ago(t, 12, "Configure cyclic workflow")
		scriptAt(j, `tmp\cycle_a.py`, "CMD = 'python tmp/cycle_b.py'\n")
		scriptAt(j, `tmp\cycle_b.py`, "CMD = 'python tmp/cycle_a.py'\n")
		scriptAt(j, `tmp\oneoff.py`, "print('once')\n")
		j.run("python tmp/cycle_a.py")
		j.run("python tmp/cycle_b.py")
		j.run("python tmp/oneoff.py")
		j.write(`.vscode\tasks.json`, `{"version":"2.0.0","tasks":[{"label":"run","command":"python tmp/cycle_a.py"}]}`)
		j.end("Tasks configured.")

		v, err := Look(t.Context(), []string{j.root}, j.sessions())
		if err != nil {
			t.Fatal(err)
		}
		reviews := v.Reviews(t.Context(), j.root, nil)
		for _, p := range []string{`tmp\cycle_a.py`, `tmp\cycle_b.py`} {
			if !v.Stays(j.path(p)) {
				t.Errorf("%s in config-anchored cycle should be retained", p)
			}
			if hit := reviewAt(reviews, j.path(p), "script"); hit != nil && !reviewProtected(*hit) {
				t.Errorf("%s reported as unprotected one-off: %+v", p, *hit)
			}
		}
		if v.Stays(j.path(`tmp\oneoff.py`)) {
			t.Errorf("unreferenced sibling tmp\\oneoff.py should not stay")
		}
		if hit := reviewAt(reviews, j.path(`tmp\oneoff.py`), "script"); hit == nil || hit.Protection != "" {
			t.Fatalf("unreferenced sibling tmp\\oneoff.py must still be detected, got %+v", reviews)
		}
	})

	t.Run("unanchored scratch cycle not retained", func(t *testing.T) {
		j := ago(t, 12, "Test scratch loop")
		scriptAt(j, `tmp\loop_a.py`, "NEXT = 'tmp/loop_b.py'\n")
		scriptAt(j, `tmp\loop_b.py`, "NEXT = 'tmp/loop_a.py'\n")
		scriptAt(j, `tmp\oneoff.py`, "print('once')\n")
		j.run("python tmp/loop_a.py")
		j.run("python tmp/loop_b.py")
		j.run("python tmp/oneoff.py")
		j.end("Done.")

		v, err := Look(t.Context(), []string{j.root}, j.sessions())
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{`tmp\loop_a.py`, `tmp\loop_b.py`} {
			if v.Stays(j.path(p)) {
				t.Errorf("unanchored scratch cycle member %s should not be marked Stays", p)
			}
		}
		reviews := v.Reviews(t.Context(), j.root, nil)
		if hit := reviewAt(reviews, j.path(`tmp\oneoff.py`), "script"); hit == nil || hit.Protection != "" {
			t.Fatalf("unreferenced sibling tmp\\oneoff.py must still be detected, got %+v", reviews)
		}
	})

	t.Run("config referencing cjs and go scripts", func(t *testing.T) {
		j := ago(t, 12, "Wire cjs and go helpers")
		scriptAt(j, `tmp\export.cjs`, "console.log(1)\n")
		scriptAt(j, `tmp\gen.go`, "package main\nfunc main() {}\n")
		scriptAt(j, `tmp\oneoff.py`, "print('once')\n")
		j.run("node tmp/export.cjs")
		j.run("go run tmp/gen.go")
		j.run("python tmp/oneoff.py")
		j.write("package.json", `{"name":"app","scripts":{"export":"node tmp/export.cjs"}}`)
		j.write("Makefile", "gen:\n\tgo run tmp/gen.go\n")
		j.end("Configured.")

		v, err := Look(t.Context(), []string{j.root}, j.sessions())
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{`tmp\export.cjs`, `tmp\gen.go`} {
			if !v.Stays(j.path(p)) {
				t.Errorf("%s referenced by project config should be retained (Stays=true)", p)
			}
		}
		reviews := v.Reviews(t.Context(), j.root, nil)
		if hit := reviewAt(reviews, j.path(`tmp\oneoff.py`), "script"); hit == nil || hit.Protection != "" {
			t.Fatalf("unreferenced sibling tmp\\oneoff.py must still be detected, got %+v", reviews)
		}
	})
}

// `python -m` must act strictly as a reuse protection signal: invoking a module
// only via -m must not flag the module or nearby files as disposable, while
// later package -m reuse must protect __main__.py without shielding unrelated
// siblings or same-task invocations.
func TestRetentionModuleInvocationProtectionOnly(t *testing.T) {
	t.Run("module-only run never flags script or outputs", func(t *testing.T) {
		j := ago(t, 14, "Render via module")
		scriptAt(j, `tmp\plot_mod.py`, "out = Path('tmp/tiles')\nfor i in range(4): fig.savefig(out / f\"tile_{i:04d}.png\")\n")
		j.run("python -m tmp.plot_mod")
		j.made(thing{`tmp\tiles\tile_0001.png`, 0.01, 5}, thing{`tmp\tiles\tile_0002.png`, 0.02, 6})
		j.end("Done.")

		if got := inspectJob(j); len(got) != 0 {
			t.Fatalf("python -m alone must not produce review findings, got %+v", got)
		}
	})

	t.Run("package -m reuse protects entry without shielding sibling or same-task", func(t *testing.T) {
		j := ago(t, 14, "Build package helpers")
		scriptAt(j, `tmp\pkg\__init__.py`, "")
		scriptAt(j, `tmp\pkg\__main__.py`, "print('pkg')\n")
		scriptAt(j, `tmp\pkg\oneoff.py`, "print('sibling')\n")
		scriptAt(j, `tmp\same_task.py`, "print('same')\n")
		j.run("python tmp/pkg/__main__.py")
		j.run("python tmp/pkg/oneoff.py")
		j.run("python tmp/same_task.py")
		j.run("python -m tmp.same_task")
		j.end("Initial build done.")

		j.began = j.began.Add(4 * 24 * time.Hour)
		j.ask("Run package again")
		j.run("python -u -m tmp.pkg")
		j.end("Ran package.")

		got := inspectJob(j)
		if hit := reviewAt(got, j.path(`tmp\pkg\__main__.py`), "script"); hit != nil && !reviewProtected(*hit) {
			t.Errorf("reused package entry tmp\\pkg\\__main__.py reported unprotected: %+v", *hit)
		}
		for _, script := range []string{`tmp\pkg\oneoff.py`, `tmp\same_task.py`} {
			if hit := reviewAt(got, j.path(script), "script"); hit == nil || hit.Protection != "" {
				t.Errorf("%s must still be reported as unprotected one-off, got %+v", script, got)
			}
		}
	})
}
