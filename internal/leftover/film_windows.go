package leftover

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// remark is what was said of films in a turn. It is heard wider than what must
// not go: all it does is to leave the takes of a film alone.
type remark struct {
	span
	asks    bool   // the user said something
	job     bool   // in so many words that it is something new
	pleased bool   // that was all they said
	speaks  bool   // they spoke of videos, or of cutting them
	again   string // they came back to one, in these words
	live    bool   // what was recorded happens only once
	waits   bool   // the film is a sample, or another one is still to come
	tidies  bool   // the user wants room on the disk, and an agent looks at everything
}

// errand is how long a message is that asks for something new, in letters.
const errand = 1000

var (
	pleased = regexp.MustCompile(`好|谢|可以|行|棒|不错|赞|完美|没问题|收到|辛苦|满意|嗯|收工|搞定|[发传]了|上传|发布|👍|\b(?:ok(?:ay)?|thanks?|thank you|great|good|nice|perfect|love|lovely|awesome|excellent|cool|done|works|uploaded|published|shipped|ship it)\b`)
	fine    = strings.NewReplacer("不错", "好", "先这样", "", "就这样", "", "先到这", "")
	// But something is still to be done, or asked.
	but    = regexp.MustCompile(`[?？]|但|不过|就是|只是|不[行对太]|还|再|改|换|加|去掉|调|缺|漏|错|慢|快|如果|要是|先|等|能不能|帮|第|一下|\b(?:but|however|except|though|can you|could you|please|make|change|add|remove|fix|too|instead|also|more|need|want|wait|until|when|if|next|now)\b`)
	speaks = regexp.MustCompile(`录[像屏制]|录的|视频|影片|片子|片段|原片|成片|短片|长片|样片|素材|镜头|画面|剪|[那这][几一两]?段|第.{1,3}[段条版]|分段|\b(?:videos?|clips?|footage|takes?|raw|recordings?|films?|movies?|shots?|(?:re-?)?(?:cut|edit)s?)\b`)
	again  = regexp.MustCompile(`上次|上回|之前|以前|先前|昨天|前天|前几天|那[个条段次几些]|重新?剪|再剪|再(?:出|做|来)|[英中日竖横短长新]\S{0,2}版|\b(?:last|previous|earlier|that|those|again|re-?cut|re-?edit|another version)\b`)
	live   = regexp.MustCompile(`我来(?:讲|说|玩|操作|打|唱|跳|演|弹|按|示范)|录我|直播|会议|开会|采访|访谈|讲课|上课|婚礼|\b(?:meeting|interview|live ?stream|webinar|wedding|record me|i(?:['’]ll| will) (?:play|talk|present|speak|perform|sing|teach))\b`)
	waits  = regexp.MustCompile(`样片|样稿|小样|初版|初稿|粗剪|试剪|草稿|(?:没问题|确认|同意|满意|通过)[^，。\n]{0,6}(?:后|的话|再)|[还尚][没未]剪|待剪|(?:明天|后天|下周|回头|晚点|稍后|之后|以后|下次|下一[集条期])[^，。\n]{0,8}(?:剪|做|合成|拼|出)|\b(?:rough cut|first cut|draft|sample (?:film|video|cut|clip)|once you|waiting for|before i (?:cut|make|render))\b`)
	// The takes are asked for as well.
	apiece = regexp.MustCompile(`单独|每[一]?[段个条][^，。\n]{0,4}(?:也|都要|给|留|一份)|我?自己[^，。\n]{0,6}(?:剪|用)|\b(?:each (?:clip|take|one)|separately|individual(?:ly)?|my own|uncut)\b`)
	tidies = regexp.MustCompile(`空间|体积|占用|瘦身|\bdisk\b|\bspace\b`)
	// To want them kept, in words that are about nothing else.
	spared = func() *regexp.Regexp {
		const (
			what = `(?:原始|素材|原片|分段|片段|录[像屏制]|录的|\b(?:takes?|footage|clips?|recordings?)\b)`
			gone = `(?:别|不要|不能|不许|先不|勿)[^，。,\n]{0,3}(?:删|清|扔|丢)|\b(?:don['’]?t|do not|never) (?:delete|remove|wipe)\b`
		)
		return regexp.MustCompile(what + `[^，。,\n]{0,10}(?:` + gone + `|留着|保留|先留|留下|留一|还有用|还要用|\b(?:stay|kept)\b)|(?:` + gone + `|保留|留着|留下|\bkeep\b)[^，。,\n]{0,12}` + what)
	}()
)

// films listens for all of these. In a long text the same words are about how to
// record.
func (h *hearer) films(v voice, low string) {
	if v != final && (v != user || !h.person) {
		return
	}
	low = simple.Replace(low)
	w := remark{span: span{from: h.now, to: h.now, by: h.id}}
	letters := utf8.RuneCountInString(low)
	if v == final {
		w.waits = waits.MatchString(low)
	} else {
		h.wants = h.wants || material.MatchString(low)
		w.asks, w.job = true, letters > errand
		w.speaks = speaks.MatchString(low)
		w.pleased = letters <= 60 && pleased.MatchString(low) && !but.MatchString(fine.Replace(low))
	}
	if v == user && letters <= short {
		h.t.spares = h.t.spares || spared.MatchString(unkept.ReplaceAllString(low, ""))
		w.live, w.waits = live.MatchString(low), waits.MatchString(low) || apiece.MatchString(low)
		w.tidies = tidies.MatchString(low) || asking.MatchString(low)
		if w.speaks {
			w.again = low
		}
	}
	if w != (remark{span: w.span}) {
		h.t.words = append(h.t.words, w)
	}
}
