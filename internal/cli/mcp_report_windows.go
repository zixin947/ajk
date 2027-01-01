package cli

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zixin947/ajk/internal/scan"
)

func (p *mcpProject) enable(ffmpeg, report string) error {
	for _, name := range []string{ffmpeg, report} {
		if name == "" {
			continue
		}
		if !scan.LocalProject(name) || !filepath.IsLocal(filepath.Base(name)) || strings.Contains(name[2:], ":") {
			return errors.New("只接受本机绝对路径")
		}
		dir, err := scan.ResolvePath(filepath.Dir(name))
		if err != nil || !strings.EqualFold(dir, filepath.Dir(name)) ||
			strings.HasPrefix(strings.ToLower(dir+`\`), strings.ToLower(p.root+`\`)) {
			return errors.New("解码器和报告须放在项目以外的实际本机目录中")
		}
	}
	if ffmpeg != "" {
		st, err := os.Lstat(ffmpeg)
		if err != nil || !st.Mode().IsRegular() || !strings.EqualFold(filepath.Base(ffmpeg), "ffmpeg.exe") {
			return errors.New("请指定可信的 ffmpeg.exe")
		}
	}
	if report != "" {
		if _, err := os.Lstat(report); !os.IsNotExist(err) || !strings.EqualFold(filepath.Ext(report), ".html") {
			return errors.New("报告必须是尚不存在的 .html 文件")
		}
	}
	p.investigate, p.ffmpeg, p.report = true, ffmpeg, report
	return nil
}

type finding struct {
	Group   string `json:"group,omitempty" jsonschema:"group 与 path 二选一。分组只代表匹配的成员"`
	Path    string `json:"path,omitempty" jsonschema:"项目相对路径，包括规则遗漏的文件"`
	Role    string `json:"role" jsonschema:"input / deliverable / intermediate / tool / unknown"`
	Verdict string `json:"verdict" jsonschema:"keep / review / uncertain"`
	Reason  string `json:"reason" jsonschema:"说明支持这一用途的具体证据，勿抄录私密内容"`
	Doubt   string `json:"doubt" jsonschema:"反证、缺失信息、重建风险等"`
}
type analysisQuery struct {
	InspectRequest
	Goal     string    `json:"goal" jsonschema:"概括任务目的，区分已知目标与推测"`
	Findings []finding `json:"findings" jsonschema:"提交一份报告（1 至 100 项）"`
}
type advice struct {
	Target     string `json:"target"`
	Role       string `json:"role"`
	Suggested  string `json:"suggested"`
	Protection string `json:"protection,omitempty"`
	Verdict    string `json:"verdict"`
	Reason     string `json:"reason"`
	Doubt      string `json:"doubt"`
}
type analysisReport struct {
	ScannedAt string   `json:"scannedAt"`
	Goal      string   `json:"goal"`
	Warnings  int      `json:"warnings"`
	Advice    []advice `json:"advice"`
	Saved     bool     `json:"saved"`
}

var reportTemplate = template.Must(template.New("analysis").Parse(`<!doctype html>
<html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">
<title>AJK · 文件用途复核</title>
<style>body{font:16px/1.65 system-ui;color:#162e39;background:#f4f6f7;max-width:54rem;margin:3rem auto;padding:0 1rem;overflow-wrap:anywhere}
article{background:white;border:1px solid #d9e3e7;padding:1rem 1.4rem;margin:1rem 0;border-radius:.7rem}
h2{font-size:1.1rem;margin:0}small,b{color:#176550}p{margin:.5rem 0}aside{color:#735124}</style>
<small>AJK / WINDOWS　·　扫描时间 {{.ScannedAt}}</small><h1>文件用途复核</h1>
<p>外部 AI 对任务的理解：{{.Goal}}</p><aside>以下是模型建议，不是清理清单。{{if .Warnings}}扫描有 {{.Warnings}} 处提示，可能遗漏文件。{{end}}</aside>
{{range .Advice}}<article><b>{{.Verdict}} · {{.Role}}</b><h2>{{.Target}}</h2>
<p>模型建议：{{.Suggested}}{{if .Protection}} · 保留原因：{{.Protection}}{{end}}</p>
<p>依据：{{.Reason}}</p><aside>仍需核实：{{.Doubt}}</aside></article>{{end}}</html>`))

func submitAnalysis(_ context.Context, s *evidenceSnapshot, q analysisQuery) (analysisReport, error) {
	fail := errors.New("请核对报告的目标、条数、分组、路径、用途、建议及依据")
	valid := func(text string) bool {
		return strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= 600 && strings.IndexFunc(text, unicode.IsControl) < 0
	}
	if !valid(q.Goal) || len(q.Findings) < 1 || len(q.Findings) > 100 {
		return analysisReport{}, fail
	}
	roles := map[string]string{"input": "原始输入", "deliverable": "交付物", "tool": "可复用工具", "intermediate": "中间产物", "unknown": "用途未知"}
	verdicts := map[string]string{"keep": "保留", "review": "人工复核", "uncertain": "无法确定"}
	r := analysisReport{Goal: q.Goal, ScannedAt: s.at, Warnings: s.warnings}
	i := s.index
	for _, a := range q.Findings {
		if (a.Group == "") == (a.Path == "") || !valid(a.Reason) || !valid(a.Doubt) || roles[a.Role] == "" || verdicts[a.Verdict] == "" {
			return analysisReport{}, fail
		}
		target := a.Path
		suggested := verdicts[a.Verdict]
		protection := ""
		if a.Role == "deliverable" || a.Role == "input" {
			protection = "模型将其标为" + roles[a.Role]
		}
		if a.Group != "" {
			n := slices.IndexFunc(s.groups, func(g evidenceGroup) bool { return g.Group == a.Group })
			if n < 0 {
				return analysisReport{}, fail
			}
			g := s.groups[n]
			target = g.Path
			if g.Protection != "" {
				protection = protectionWords[g.Protection]
				if protection == "" {
					protection = "本地规则要求保留"
				}
			}
			if g.HasList {
				target += "（仅清单成员：" + strings.Join(g.Examples, "、") + " 等）"
			}
		} else {
			e, err := i.entry(target)
			if err != nil || e.Path == "." {
				return analysisReport{}, fail
			}
			target = filepath.ToSlash(e.Path)
			full := filepath.Join(i.project.root, e.Path)
			switch {
			case scan.Protected(i.protect, scan.Item{Path: full}):
				protection = "命中用户保护设置"
			case i.view.Stays(full):
				protection = "保留要求、交付清单或静态依赖"
			case i.view.Shown(full):
				protection = "用户或交付记录提到该路径"
			case protection == "":
				protection = protectionWords[i.view.CopyProtection(full)]
			}
		}
		if protection != "" {
			a.Verdict = "keep"
		}
		r.Advice = append(r.Advice, advice{Target: target, Role: roles[a.Role], Suggested: suggested, Protection: protection, Verdict: verdicts[a.Verdict], Reason: a.Reason, Doubt: a.Doubt})
	}
	if path := i.project.report; path != "" {
		var b bytes.Buffer
		if reportTemplate.Execute(&b, r) != nil || saveAnalysis(path, &b) != nil {
			return analysisReport{}, errors.New("报告无法新建，已有报告不会被覆盖")
		}
		r.Saved = true
	}
	return r, nil
}

func saveAnalysis(path string, content io.Reader) error {
	parent := filepath.Dir(path)
	real, err := scan.ResolvePath(parent)
	if err != nil || !strings.EqualFold(real, parent) {
		return errUnavailable
	}
	dir, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer dir.Close()
	name := filepath.Base(path)
	f, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	created, err := f.Stat()
	if err == nil {
		_, err = io.Copy(f, content)
	}
	err = errors.Join(err, f.Close())
	if err != nil && created != nil {
		// Do not remove an existing report or a replacement on a failed save.
		if now, e := dir.Lstat(name); e == nil && os.SameFile(created, now) {
			err = errors.Join(err, dir.Remove(name))
		}
	}
	return err
}
