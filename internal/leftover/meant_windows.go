package leftover

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// A project often has several films, each with its own folder of takes. "食堂那条
// 再短一点" is about one of them, and leaves the takes of the others alone. People
// call a film by what it is about, and so do agents when they name one.

// kindless are words in such names that tell none from another.
var (
	kindless = strings.Fields(`录制 录屏 录像 录影 片段 素材 原片 成片 视频 影片 短片 预告 画面 镜头 演示 教程 教学 操作 讲解 介绍 宣传
		流程 步骤 怎么用 使用 说明 培训 指南 完整 最终 正式 竖版 横版 新版 旧版 版本 测试 临时 文件 分段 合成 剪辑 输出`)
	kindlessToo = listed(`video videos film films movie clip clips take takes shot shots footage record recorded recording recordings
		screen screens screencast capture captures demo demos tour guide tutorial walkthrough intro trailer teaser promo howto
		final master draft edit edited full short long large small wide tall vertical horizontal version part parts scene scenes
		temp temporary output export exports render renders source original test sample with from this that your`)
	wording = compile(`[a-z]{3,}|\p{Han}{2,}`)
	// With these it may be about several films, or about this one after all.
	mixesUp = compile(`[另都每跟和借拿照按]|一样|两[条个段批]|全部|所有|其[他它余]|第[一二三四五几\d]|[上前]一|最早
		|\b(?:both|all|each|every|other|another|like|same|and|first|second)\b`)
	// "我自己都跟不上" has a word for several in it, and is about one.
	stressed = compile(`(?:自己|人|谁|啥|什么|根本|连[^，。\n]{1,6})都|跟[不得]`)
	// Of several, one that is not the last.
	numeral = compile(`第[一二两三四五六\d]条|[上前]一条|\b(?:first|second|previous) (?:one|video|film|clip)\b`)
	// What follows the name of one, as people say it.
	aFilm = compile(`
		^[^，。\n]{0,4}(?:[那这](?:[条支部]|[几两三四五六\d] ?[段条])|[影短]片|片子|视频|录[像屏制一]|录的)(?:的?(?:原始|原)?(?:录[像屏]|素材|片段)|那?几?[段条个])?
		|^ ?(?:one|videos?|films?|clips?|takes|footage|recordings?|demo|guide|tour)\b
	`)
)

// wordsIn takes a name apart, and says which of its words tell what it is about:
// 考勤 of 考勤怎么用, and booking of booking-footage.
func wordsIn(name string) (all, about []string) {
	name = strings.ToLower(name)
	for _, k := range kindless {
		if strings.Contains(name, k) {
			all, name = append(all, k), strings.ReplaceAll(name, k, " ")
		}
	}
	for _, w := range wording.FindAllString(name, 50) {
		all = append(all, w)
		if len(w) > 3 && !kindlessToo[w] { // two Chinese letters are six bytes
			about = append(about, w)
		}
	}
	return all, about
}

// batches are the films, and the folders of takes, there are.
func (s *scene) batches() []*node {
	if s.batch == nil {
		s.batch = append([]*node{}, s.films()...)
		s.top.each(func(n *node) {
			for name := range n.kids {
				if kindOf(name) == media && n.shed() != nil {
					s.batch = append(s.batch, n)
					return
				}
			}
		})
	}
	return s.batch
}

// titled is a word people may call a film by, once it is there.
type titled struct {
	name  string
	since int64
}

// apiece finds what the takes in n and their film are called, and what the others.
func (s *scene) apiece(n *node, c *cut) {
	add := func(to *[]string, name string) {
		_, about := wordsIn(name)
		*to = append(*to, about...)
	}
	n.each(func(k *node) {
		if len(c.names) < 200 {
			add(&c.names, title(k))
		}
	})
	for d := range n.above() {
		if d.shed() != nil {
			add(&c.names, d.name)
		}
	}
	for _, f := range c.of {
		add(&c.names, title(f))
	}
	// What the user called it when they asked for it.
	asked := ""
	for _, w := range s.words {
		if c.mine[w.by] && w.to >= n.first-slack && w.from <= c.over+slack {
			asked += w.text + "\n"
		}
	}
	add(&c.asked, asked)
	for _, o := range s.batches() {
		if o.holds(n) || slices.Contains(c.of, o) {
			continue
		}
		c.others = append(c.others, o)
		_, about := wordsIn(title(o))
		for _, a := range about {
			if !strings.Contains(asked, a) {
				c.foreign = append(c.foreign, titled{a, o.first})
			}
		}
	}
}

// names says that a text has something of what these takes are called. Two
// letters of a longer Chinese name are enough.
func names(list []string, text string) bool {
	return slices.ContainsFunc(list, func(name string) bool {
		if name[0] < utf8.RuneSelf {
			return strings.Contains(text, name)
		}
		runes := []rune(name)
		for i := range len(runes) - 1 {
			if strings.Contains(text, string(runes[i:i+2])) {
				return true
			}
		}
		return false
	})
}

// others says that the user spoke of another film, or of the takes of one, and
// that nothing in the message may be about these.
func (s *scene) others(c cut, w remark) bool {
	key := message{w.from, w.by, w.text}
	is, known := c.apart[key]
	if !known {
		is = s.speaksOfOthers(c, w)
		c.apart[key] = is
	}
	return is
}

func (s *scene) speaksOfOthers(c cut, w remark) bool {
	if w.unread && !names(c.names, w.text) && s.toldOf(c, w) {
		return true
	}
	if w.text == "" || names(c.names, w.text) || mixesUp.MatchString(w.text) {
		return false
	}
	did := func(n *node) bool {
		return slices.ContainsFunc(n.said, func(m mention) bool { return m.session == w.by && m.voice == command && m.at <= w.from })
	}
	ours := c.mine[w.by] || slices.ContainsFunc(c.of, did)
	// Another one was made there, or that was the last thing they did.
	made, just := false, false
	for _, t := range s.turns {
		if t.by == w.by && t.from < w.from-slack && slices.ContainsFunc(c.others, func(o *node) bool { return t.has(o.first) }) {
			made, just = true, w.from-t.to < pause
		}
	}
	stays, named, left := w.keeps || w.spares || w.raw, false, w.text
	for _, o := range c.foreign {
		if o.since > w.to+slack {
			continue // nobody could speak of it yet
		}
		for _, part := range clauses(left) {
			before, its, after := parted(part, o.name)
			// What is to stay has its name right before that. Anywhere else it may
			// tell until when, or what for.
			if its == "" || stays && (lasting.MatchString(before) || !lasting.MatchString(after) && !raws.MatchString(its)) {
				continue
			}
			named, left = true, strings.Replace(left, part, before+" "+after, 1)
		}
	}
	if named {
		// To the agent that made this film, and no other yet, it is about this one.
		return len(c.names) > 0 && (made || !ours) && !footage.MatchString(left) && !raws.MatchString(left)
	}
	// What names none is about the one they just made.
	return just && !ours && !stays && !again.MatchString(w.text) && !names(c.asked, w.text)
}

// toldOf says that the agent named another film then, or the takes of one, by where
// it is, and had nothing to do with these.
func (s *scene) toldOf(c cut, w remark) bool {
	of := func(n *node) bool {
		return slices.ContainsFunc(n.said, func(m mention) bool { return m.session == w.by && (m.voice == told || m.voice == final) && w.has(m.at) })
	}
	return slices.ContainsFunc(c.others, of) && !c.touched(w) && !c.viewed(w) && !of(c.takes)
}

// parted takes the name of a film out of a sentence, with the word for a film, or
// for its takes, that follows. Without such a word it may be a page in this one.
func parted(text, name string) (before, its, after string) {
	for from := 0; ; {
		at := strings.Index(text[from:], name)
		if at < 0 {
			return text, "", ""
		}
		at += from
		from = at + len(name)
		if name[0] < utf8.RuneSelf && at > 0 && !loose(text[at-1]) {
			continue // a part of another word
		}
		if film := aFilm.FindString(text[from:]); film != "" {
			from += len(film)
			return text[:at], text[at:from], text[from:]
		}
	}
}
