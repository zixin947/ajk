package leftover

import (
	"iter"
	"slices"
	"strings"
	"unicode/utf8"
)

// What a person, or an agent, says must not go is heard in many words, and
// rather too much of it than too little. What they say may go is not taken from
// their words at all: there is always one more way to take it back.

// staying are the words for keeping something that mean nothing else. Every
// pattern that listens for that has them, and some have more of their own.
const staying = `
	留着|保留|先留|留下|还有用|还[要会能得]用|用得[上到着]|会用到|存[好着]|存起来|收好|备份着|备份[好起]|归档|存档|封存
	|\b(?:h(?:ang|old) on to|somewhere safe|archive (?:it|them|this|that|those|these))\b`

// Weaker words. The user means them. What an agent says when it is done, and
// even more so at work, has other uses for some.
const (
	atWork = `保留|留着|留著|留下|先留|要留|得留|\bkeep\b|\bkept\b|\bpreserved?\b|\bretain(?:ed)?\b`
	atEnd  = atWork + `
		|需要的(?:文件|东西|素材|资源|内容)|还要|要用|在用|还需要|继续用|会用到|时(?:还)?需要|必需|唯一|原件
		|手动改|手改|妥善保管|跑不起来|会报错|(?:无法|不能)重新|被[^，。,]{0,12}(?:引用|指着)|运行时会|缺了
		|\bstill (?:need|use|want|using)|\bin use\b|\bleave .{0,30}\b(?:alone|as is|there)\b
		|\b(?:is|are) required\b|\bneeded (?:at|for|by|to)\b|\bused by\b|\bneeds? to stay\b|\bshould stay\b
		|\bwill break\b
	`
)

var (
	// A place is in quotes, or a full path.
	quote = compile("`([^`\n]+)`" + `
		|"([^"\n]+)"|“([^”\n]+)”|‘([^’\n]+)’|「([^」\n]+)」|『([^』\n]+)』|《([^》\n]+)》
		|([a-z]:[\\/][^\s，,。；;：（(“"、]+)
	`)
	asking = compile(`删|清|移除|\b(?:delete|remove|clean)|\b(?:can|may|can['’]?t) go\b`)
	// No, as an answer.
	denial = compile(`
		^(?:先?不|否|跳过|skip\b|别|勿|等|先|稍|暂|算了|以后|放着|放一?放|再看|再等|过几?[一两三]?[天周]
			|明天|晚点|回头|没|客户|我还?[要没再]|no\b|nope|not\b|don['’]?t|wait|hold|stop|later|leave|keep
			|i (?:might|may|still|need))|(?:先?不用|不要|再说|再看看|以后再|还没|过.{0,4}再|自己删)
	`)

	mustNotDelete = compile(`
		(?:不要|别|不能|不可以?|不得|不许|不准|勿|不用|不必|不该|不应该?|不宜|不建议|不需要|没必要|无需|禁止
		|严禁|暂不|先不)([^，。,；;！!？?\n]{0,24}?)(?:删|清|移除|扔|丢|[搞弄整]没|干掉|抹掉)
	`)
	// "Those we do not need can go" is no such thing.
	allowed  = compile(`^的|可以|可$|能|就|用|需要|留`)
	mustStay = compile(`
		不(?:再|随便|直接|手动|轻易|乱|许|准)?(?:删|清理|清掉|清空|移除|扔|丢)|(?:删|动|丢|清)不得
		|(?:不要|别|不能|不可以?|不得|不许|不准|勿|禁止|严禁)(?:再|随便|乱|去|轻易|手动|给我|先)?(?:动|碰|管|处理)
		|\b(?:do not|don['’]?t|never|must not|mustn['’]?t|cannot|can['’]?t|should not|shouldn['’]?t|would not
			|wouldn['’]?t|not safe to|isn['’]?t safe to|not to|avoid|against|not) ?(?:[\w'’]+ ){0,2}(?:delet\w*
			|remov\w*|discard\w*|touch\w*|wip(?:e|ing)|eras\w*|clean\w*|clear\w*|empty\w*|rm|get(?:ting)? rid
			|los(?:e|ing))\b
		|\bnothing (?:\w+ ){0,3}(?:deleted|removed|touched|lost)\b|\bhands off\b
	`)
	keeps = compile(atEnd + `|` + staying + `
		|还用|用得|有用|会用|放着|保存|千万别|恢复|谁让你|留(?:到|给|好|一下|一份|个底|[：:，,。.！!]|$)|没看完
		|没用完|没有备份|这一份|(?:很|非常|比较|都|是|挺|太)重要|重要的?(?:文件|东西|素材|资料|数据|内容)|原样
		|不是垃圾|拿来|还得|[要得去会]拿(?:走|去)|别收拾|先放
		|\bneed (?:it|them|this|that|those|these)\b|\bneed .{1,40}\b(?:for|later)\b|\busing\b|\bonly copy\b
	`)
	weak   = map[voice]*pattern{user: keeps, final: compile(atEnd), told: compile(atWork)}
	unkept = compile(`
		(?:不需要|不用|不必|无需|没必要|不再|没有?)再?(?:保留|留着|留下)
		|(?m:(?:不再?|没有?|无)(?:需要|必要)(?:的|了|[ ，,。；;！!、）)]|$))|不再需要|\bno need to keep
		|\bonly needed\b|\bkeep (?:it|this) (?:lean|light|short|simple|small)\s*[.!?]?\s*$
	`)
	// A question that names nothing: "which of them are not to be deleted?" With
	// a colon after it, the answer follows.
	which = compile(`
		(?m)哪(?:几个|一?[些个])(?:东西|文件夹?|目录|内容|项目?|部分)?(?:是
			|还)?(?:不(?:需要|用|能|可以|可|要|该|应该?|必)|别|要|需要|应该?|得)?(?:直接|被)?(?:删除?|清[理掉]?
			|动|留[着下]?|保留)掉?(?:的|呢|吗|啊)?[ ”"]*(?:[?？。！!，,；;]|$)
		|\b(?:which|what)\b[^.,;:?!\n]{0,80}\?
	`)
	// What is there now, as an agent says it.
	remains = compile(`留下(?:了|的|来|东西|什么|任何|痕迹|残留)`)
	mayGo   = compile(`
		(?:可以|可|能)(?:直接|放心|随时|一并|安全地?|整个|全部|都)*(?:删|清|移除|扔)
		|\b(?:can|may) (?:\w+ )?(?:go|be (?:\w+ )?(?:deleted|removed))\b|\bsafe to (?:delete|remove)
	`)
	// The other half of "this can go, that cannot".
	unlike   = compile(`(?:不行|不能|不可以?|别|不要|不是?|留|要)[。.！! ]*$|\bcan['’]?t[。.！! ]*$|(?:^|[，, ])(?:not|不是|不是说) `)
	contrast = compile(`不|别|留|要|\bcan['’]?t\b|\bnot\b`)
	whole_   = compile(`整个[^，。]{0,4}(?:别|不要)动`)
	// Everything but these.
	except = compile(`
		除了? ?([^，,。\n]{1,120}?)(?: ?(?:以外|之外|外))?(?:[，, ]*(?:其他|其它|其余|别的|剩下|都|全|可以|能
				|统统))|\b(?:except(?: for)?|apart from|other than|but not|everything but
			|all but) ([^,.\n]{1,120})
	`)
	others = compile(`其他|其它|其余|别的|剩下|\b(?:the rest|everything else|anything else)\b`)
	entire = compile(`
		整个[^，。]{0,4}(?:别|不要)动|里的?(?:东西|文件|内容|一切|任何)|任何|[什啥]么?都|所有|一个都
		|整个(?:项目|文件夹|目录)?|这个(?:项目|文件夹|目录)|项目里|\b(?:anything|everything|nothing|any)\b
	`)
	// To delete, and not only to change; and what is to stay whatever it is.
	losing  = compile(`删|清|移除|扔|丢|[搞弄整]没|干掉|抹掉|\b(?:delet\w*|remov\w*|discard\w*|wip\w*|eras\w*|clean\w*|clear\w*|rm|rid|los\w*)\b`)
	wonders = compile(`[?？]|有没有|是否|是不是|\b(?:whether|if (?:it|they|this|that))\b`)
	// What lies elsewhere is not what lies here.
	beyond  = compile(`(?:文件夹|目录|项目|范围|这里)(?:以|之)?外|\boutside\b`)
	holding = compile(`
		(?:留|存|收|放)着|收好|先放|别收拾|还得[^，。]{0,2}(?:用|装|看)|还要(?:用|装|看|拿)
		|[要得去会]拿(?:走|去)|\bonly copy\b|\b(?:keep|hold on to|leave) (?:it|both|all|them|that|those|these
			|everything)\b
	`)
	// It is about files, by the words for them or since nothing else is named.
	things = compile(`
		文件|东西|目录|项目|素材|资[料源]|图[片像]?|照片|视频|影片|成?片子|录[音像屏]|音频|数据|下载|包|备份
		|产物|结果|工程|[帧份版稿张段]|全部|\b(?:files?|folders?|director(?:y|ies)|projects?|images?|photos?
			|pictures?|videos?|clips?|films?|footage|audio|recordings?|data(?:set)?s?|downloads?|downloaded
			|archives?|zips?|packages?|sdk|backups?|outputs?|results?|assets?|materials?|renders?|everything
			|anything|nothing)\b
	`)
	han    = compile(`\p{Han}`)
	filler = compile(`
		不要|千万|暂时|现在|以后|明天|下[周次]|目前|随便|手动|给我|[啥什]么?|任何|所有|一[个切]|其他|其它|其余
		|别的|剩下|[这那]些?个?|它们?|自己|需要|禁止|不[能可得许准该应用必]
		|以?[别勿先再也都就还要得把了掉啊吧哦呢吗的地里我你您人请去动碰管乱]|删除?|清[空理除掉]?|移除|扔|丢|搞没
		|弄没|整没|干掉|抹掉|留|放|存|收|着|好|拾|用|看|装|拿|走|[^\p{Han}a-z]|
			\b(?:please|do|don['’]?t|not|never|must|should|shouldn['’]?t|can|can['’]?t|cannot|just|yet|now|for
			|the|a|an|of|any|all|to|up|it|them|this|that|those|these|both|there|here|i|we|you|me|my|still|need
			|want|use|later|and|or|but|so|other|others|rest|else|delete[ds]?|deleting|remove[ds]?|removing
			|discard|touch|wipe|erase|clean|clear|empty|rm|get|rid|lose|keep|hold|on|leave|be)\b
		`)
	before  = compile(`以上|上面|这[两三几些]|都|全部|这俩|它们|\b(?:both|these|those|all of|them)\b`)
	same    = compile(`也(?:一样|是|别|不要|不能|要留|得?留|同样)|同上|同理|\b(?:same (?:for|with|goes)|so (?:is|are|does))\b`)
	aboutIt = compile(`保留|留|删|\b(?:keep|delete|remove)\b`)
	isYes   = compile(`^(?:是|要|对|保留|留|✓|✔|✅|√|yes|y\b|keep)`)
	// Not all of it at once, which leaves open what is inside.
	atOnce = compile(`(?:不要|别|不能|不可以?|不应|不该)(?:直接|一键|一次性|一股脑)(?:全部|整个)?清空|整个都?(?:删|清)`)
	item   = compile(`^(\s*)(?:[-•+·]\s*|\*\s+|\d+[.)、]\s*)`)
	// Both ways to write Chinese, and words that only look like one of those.
	simple = strings.NewReplacer("别移动", "别动", "不要移动", "不要动", "刪", "删", "別", "别", "甭", "别", "還", "还", "動", "动", "丟", "丢", "掃", "扫", "著", "着", "下礼拜", "下周", "下星期", "下周",
		"没有用完", "没用完", "没用完", "没用完", "没用到", "没用完", "还没用", "没用完", "没有用", "", "没用", "", "用户", "人",
		"特别", "", "分别", "", "区别", "", "类别", "", "级别", "", "识别", "", "动画", "", "动态", "", "动作", "", "自动", "", "移动", "", "滚动", "", "启动", "", "重要的是", "", "清楚", "", "清晰", "", "清单", "", "清华", "")
	// A drive as people call it, with what is named there.
	drive = compile(`([a-z]) ?盘[里上下]?的? ?["“` + "`" + `]?[\w.\-\\/]+`)
)

// ofFiles says that a part of a sentence is so, and that it is about files and
// not about a button or a function.
func ofFiles(s string, is func(part string) bool) bool {
	for _, c := range clauses(s) {
		if !is(c) {
			continue
		}
		// Between Chinese words, a Latin one is a name.
		if left := filler.ReplaceAllString(c, ""); things.MatchString(s) || !han.MatchString(left) && (left == "" || han.MatchString(c)) {
			return true
		}
	}
	return false
}

// forbids says that something must not be deleted or touched.
func forbids(s string) bool {
	if mustStay.MatchString(s) {
		return true
	}
	for from := 0; from < len(s); {
		at := mustNotDelete.FindStringSubmatchIndex(s[from:])
		if at == nil {
			return false
		}
		if !allowed.MatchString(s[from+at[2] : from+at[3]]) {
			return true
		}
		_, n := utf8.DecodeRuneInString(s[from+at[0]:])
		from += at[0] + n
	}
	return false
}

// claim is one such saying. The places it is about are named in the first of
// the parts that names any, or in all of the rest.
type claim struct {
	parts  []string
	rest   bool
	whole  bool // of the place as a whole, and not of all that is in it
	all    bool // of the whole project
	firm   bool // something is not to be deleted, whether it is clear what or not
	kept   bool // an agent only tells that it did not delete it
	future bool // intended reuse, not a status update
}

var (
	keptAlready = compile(`
		(?:也|都|均|已经?|仍然?|还|一并|被)+保留(?:了|着|在|下来)?|保留(?:了|着|在|下来)|(?:还|都|仍)?留着
		|留下了|\b(?:kept|preserved|retained)\b
	`)
	urges     = compile(`建议|请|要|需|必须|应|最好|务必|得|先|别|\b(?:should|must|please|needs?|recommend\w*|have|to be)\b`)
	futureUse = compile(`(?:供|留待|用于|以便|方便|用来|便于|备)[^。；\n]{0,12}(?:后续|以后|日后|追溯|复现|重现|复查|核验|备查)
		|(?:后续|以后|日后|下次)[^。；\n]{0,10}(?:使用|分析|追溯|复现|复查|要用|会用|再用)
		|\b(?:for|to allow) (?:later|future|further|subsequent) (?:analysis|use|review|reference|verification|reproduction)
		|\bfor (?:traceability|reproducibility|auditing)\b`)
)

// kept says that a sentence tells of no more than that. "It should be kept" does.
func kept(firm string) bool {
	rest := keptAlready.ReplaceAllString(firm, "")
	return rest != firm && !urges.MatchString(firm) && !urged(rest) && !futureUse.MatchString(firm)
}

func urged(firm string) bool { return forbids(firm) || keeps.MatchString(firm) }

// short is how long a message is that speaks of one matter, in letters.
const short = 300

// claims looks for them in a text in lower case.
func claims(text string, v voice) (out []claim) {
	clean := func(s string) string {
		s = unkept.ReplaceAllString(simple.Replace(s), "")
		if v == user {
			s = which.ReplaceAllString(s, "，")
		} else {
			s = remains.ReplaceAllString(s, "")
		}
		return s
	}
	plain := clean(text)
	wipes := asking.MatchString(plain) || v == user && strings.Contains(plain, "不要")
	if !forbids(plain) && !keeps.MatchString(plain) && !futureUse.MatchString(plain) && !(wipes && (except.MatchString(plain) || contrast.MatchString(plain))) {
		return nil
	}
	one := func(s string) claim {
		firm := clean(s)
		return claim{parts: []string{s}, whole: atOnce.MatchString(firm) && !keeps.MatchString(firm), firm: !beyond.MatchString(firm) && ofFiles(firm, func(c string) bool {
			return forbids(c) && losing.MatchString(c) || holding.MatchString(c)
		})}
	}
	brief := v == user && utf8.RuneCountInString(text) <= short
	lines := strings.Split(text, "\n")
	if v != told {
		out = tables(lines, clean, one)
	}
	prior, block := "", "" // the line before, and the list it is in
	listed := 0            // the lines up to here were taken as items already
	for i, line := range lines {
		if len(out) > 5000 {
			break // no message says that much
		}
		parts := sentences(line)
		open := false // the rest of the line lists what is to stay
		for k, s := range parts {
			if len(out) > 5000 {
				break
			}
			firm := clean(s)
			if wipes && v != told {
				for _, m := range except.FindAllStringSubmatch(s, 5) {
					out = append(out, one(m[1]+m[2]))
				}
			}
			strong := forbids(firm)
			if v == user && strong && !beyond.MatchString(firm) && (wipes || whole_.MatchString(firm)) && ofFiles(firm, func(c string) bool {
				return forbids(c) && (others.MatchString(firm) || entire.MatchString(firm))
			}) {
				out = append(out, claim{parts: []string{s}, all: true})
			}
			offer := mayGo.MatchString(firm)
			if open || k > 0 && len(out) > 0 && same.MatchString(firm) {
				out = append(out, one(s))
			}
			if v != told && wipes {
				for _, c := range clauses(s) {
					if unlike.MatchString(strings.TrimSpace(clean(c))) {
						out = append(out, one(c))
					}
				}
			}
			if !strong && !weak[v].MatchString(firm) && !(v != told && !offer && futureUse.MatchString(firm)) {
				continue
			}
			// "Is that still needed?" does not say so. "Can it stay?" does.
			if !strong && wonders.MatchString(firm) && !weak[told].MatchString(firm) {
				continue
			}
			if !strong && (v == told || v == final && offer) {
				// An agent speaks of several things in one sentence.
				for _, c := range clauses(s) {
					if !weak[v].MatchString(clean(c)) {
						continue
					}
					it := claim{parts: []string{c}, kept: v == final && kept(clean(c))}
					if offer {
						it.parts = append(it.parts, s)
					}
					out = append(out, it)
				}
				continue
			}
			c := one(s)
			c.kept = v == final && kept(firm)
			c.future = v == final && futureUse.MatchString(firm)
			if c.future && !offer {
				// A handover can put the link in its own paragraph, separated
				// by a blank line. Do not scan forward into another section.
				for _, next := range lines[i+1 : min(len(lines), i+4)] {
					next = strings.TrimSpace(next)
					if next == "" {
						continue
					}
					if strings.HasPrefix(next, "[") && strings.Contains(next, "](") && strings.HasSuffix(next, ")") && !mayGo.MatchString(next) {
						c.parts = append(c.parts, next)
					}
					break
				}
			}
			switch {
			case brief:
				// What it does not name, the rest of the message does.
				c.rest = true
				c.parts = append(c.parts, lines...)
			case before.MatchString(firm) && k > 0:
				c.parts = append(c.parts, strings.Join(parts[max(0, k-8):k], "\n"))
			case before.MatchString(firm):
				c.parts = append(c.parts, block)
			case k > 0:
				c.parts = append(c.parts, parts[k-1])
			case !strings.HasPrefix(line, "#"):
				c.parts = append(c.parts, prior)
			}
			if !brief && k+1 < len(parts) {
				c.parts = append(c.parts, strings.Join(parts[k+1:min(len(parts), k+3)], "\n"))
			}
			out = append(out, c)
			open = open || v != told && strings.ContainsAny(strings.TrimRight(s, ":： "), ":：")
			if !brief && k == len(parts)-1 && v != told {
				for n, next := range below(line, lines[i+1:]) {
					if n += i + 1; n < listed {
						continue
					}
					listed = n + 1
					for _, s := range sentences(next) {
						it := one(s)
						item := clean(s)
						it.kept = c.kept && !urged(item)
						it.future = c.future && !offer && !mayGo.MatchString(item)
						out = append(out, it)
					}
				}
			}
		}
		if len(parts) > 0 {
			if item.MatchString(line) && item.MatchString(prior) && len(block) < 4000 {
				block += "\n" + line
			} else {
				block = line
			}
			prior = line
		}
	}
	return out
}

// tables reads those that have a column for what is to stay, or one that says
// whether it does.
func tables(lines []string, clean func(string) string, one func(string) claim) (out []claim) {
	cells := func(s string) []string { return strings.Split(strings.Trim(strings.TrimSpace(s), "|"), "|") }
	for i := 0; i+2 < len(lines); i++ {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "|") || !strings.Contains(lines[i+1], "--") {
			continue
		}
		for col, head := range cells(lines[i]) {
			firm := clean(head)
			stays := forbids(firm) || keeps.MatchString(firm)
			if !stays && !aboutIt.MatchString(firm) {
				continue
			}
			asks := strings.ContainsAny(head, "?？吗") || strings.Contains(head, "是否") || strings.Contains(firm, "keep")
			for _, line := range lines[i+2 : min(len(lines), i+500)] {
				row := cells(line)
				if !strings.HasPrefix(strings.TrimSpace(line), "|") || col >= len(row) {
					break
				}
				switch cell := strings.TrimSpace(clean(row[col])); {
				case asks && stays && isYes.MatchString(cell), asks && !stays && !isYes.MatchString(cell):
					out = append(out, one(line))
				case stays && !asks:
					out = append(out, one(row[col]))
				}
			}
		}
	}
	return out
}

// about lists the places a claim is about, and gives the words that name them.
func (w *woods) about(c claim, here []*node, home *tree, v voice) (out []*node, words string) {
	if c.all {
		// The project it names, or else the one the agent is in.
		low := slashes(c.parts[0], false)
		for _, t := range w.trees {
			if slices.ContainsFunc(t.stems(), func(stem string) bool {
				_, rest, ok := strings.Cut(low, stem)
				return ok && !goesOn(strings.TrimPrefix(rest, "/"))
			}) {
				return []*node{t.top}, low
			}
		}
		if home != nil {
			out = append(out, home.top)
		}
		return out, ""
	}
	for i, part := range c.parts {
		hit := w.meant(part, here, home, func(n *node) {
			if v == user || plainly(n, part) {
				out = append(out, n)
			}
		})
		words += part + "\n"
		if hit && (i == 0 || !c.rest) {
			return out, part
		}
		if !c.rest && quote.MatchString(part) {
			break // it names something, only not here
		}
	}
	return out, words
}

// asked lists what a note in a project says must stay. Those for agents are
// written by the user.
func (w *woods) asked(low string, n *node, t *tree) (out []*node) {
	v := final
	switch strings.ToLower(n.name) {
	case "claude.md", "claude.local.md", "agents.md", "gemini.md":
		v = user
	}
	for _, c := range claims(low, v) {
		places, _ := w.about(c, []*node{t.top, n.parent}, t, v)
		out = append(out, places...)
	}
	return out
}

// elsewhere says that a text is about another drive, or a path outside t.
func (t *tree) elsewhere(low string) bool {
	for _, m := range abroad.FindAllStringSubmatch(low, 20) {
		if m[1]+m[2] != t.low[:1] {
			return true
		}
		if m[2] != "" {
			_, at, _ := strings.Cut(low, m[0])
			if !strings.HasPrefix(slashes(m[0]+at, false)+"/", t.low) {
				return true
			}
		}
	}
	return false
}

var abroad = compile(`([a-z]) ?盘|\b([a-z]):[\\/]`)

// aWord is a name that is one, too.
var aWord = compile(`^[A-Za-z]+$`)

// plainly says that a text means n, and not only a word that is the name of some
// file far down as well.
func plainly(n *node, low string) bool {
	return n.depth() <= 2 || !aWord.MatchString(n.name) || spelt(low, strings.ToLower(n.name))
}

// declined says that the user answers no.
func declined(text string) bool {
	text = strings.TrimLeft(simple.Replace(text), " \t\n\"'“")
	text = strings.ReplaceAll(text, "要不要", "") // a question, or whatever they like
	if utf8.RuneCountInString(text) > short {
		text = string([]rune(text)[:short])
	}
	return denial.MatchString(text) || mustStay.MatchString(text) || keeps.MatchString(unkept.ReplaceAllString(text, ""))
}

func clauses(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == '，' || r == ',' })
}

// spelt says that a text has a name in quotes, or as a part of a path.
func spelt(low, name string) bool {
	for rest, ok := low, true; ok; {
		var before string
		if before, rest, ok = strings.Cut(rest, name); ok && (strings.HasSuffix(before, "/") || strings.HasSuffix(before, `\`) || strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, `\`) || before != "" && strings.ContainsRune("`\"'", rune(before[len(before)-1]))) {
			return true
		}
	}
	return false
}

// inThere says that a text means a folder by a name that may be a word for other
// things: it is in quotes, at the end of a path, or something is in it.
func inThere(low, name string) bool {
	for from := 0; ; {
		at := strings.Index(low[from:], name)
		if at < 0 {
			return false
		}
		at += from
		from = at + len(name)
		if deeper, ok := strings.CutPrefix(low[from:], "/"); ok && deeper != "" {
			if r, _ := utf8.DecodeRuneInString(deeper); !ends(r) {
				continue
			}
		}
		ended := !goesOn(low[from:]) || strings.HasPrefix(low[from:], ". ")
		if ended && (within.MatchString(low[max(0, at-20):at]) || folder.MatchString(low[from:])) {
			return true
		}
	}
}

var (
	within = compile(`(?:[/\\"“‘「『*\x60]|\b(?:in|under|into|to|folder|directory|called|named?|(?:call|name) (?:it|them))[ :]+|(?:在|到|叫|文件夹|目录) ?)$`)
	folder = compile(`^(?:[/"”’」』*\x60]| ?(?:里|文件夹|目录|下面|folder\b|directory\b))`)
)

// below reports what a line introduces, by number: the items that follow, or
// after a colon or a heading, the lines that do. The next items of a list belong
// to the one before only when they are further in.
func below(head string, lines []string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		title := strings.HasPrefix(head, "#")
		end := strings.TrimRight(head, " *_")
		open := title || strings.HasSuffix(end, "：") || strings.HasSuffix(end, ":")
		in := -1
		if m := item.FindStringSubmatch(head); m != nil {
			in = len(m[1])
		}
		found, items := 0, false
		for i, s := range lines {
			if strings.TrimSpace(s) == "" {
				if found > 0 && !items && !title {
					return
				}
				continue
			}
			m := item.FindStringSubmatch(s)
			if found == 0 {
				items = m != nil
			}
			found++
			switch {
			case found > 60, strings.HasPrefix(s, "#"),
				m != nil && (len(m[1]) <= in || len(m[0]) == len(s)),
				m == nil && !open && !strings.HasPrefix(s, "  "),
				m == nil && items && !title && !strings.HasPrefix(s, "  "),
				!yield(i, s):
				return
			}
		}
	}
}

// sentences cuts a line. A question keeps its mark.
func sentences(s string) (out []string) {
	from := 0
	put := func(to, next int) {
		if t := s[from:to]; strings.TrimSpace(t) != "" {
			out = append(out, t)
		}
		from = next
	}
	for i, r := range s {
		n := utf8.RuneLen(r)
		switch r {
		case '?', '？':
			put(i+n, i+n)
		case '。', '！', '；', ';', '!':
			put(i, i+n)
		case '.':
			if i+1 < len(s) && s[i+1] == ' ' {
				put(i, i+1)
			}
		}
	}
	put(len(s), len(s))
	return out
}
