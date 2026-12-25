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
	there   bool   // and did so then, by hand
	job     bool   // in so many words that it is something new
	pleased bool   // that was all they said
	speaks  bool   // they spoke of videos, or of cutting them
	sounds  bool   // of music, an ending or a logo, as a film has them
	learns  bool   // they want to know something
	alters  bool   // they want something to be another way
	looked  bool   // the agent ran something then, or read it
	back    bool   // it had a question in return
	keeps   bool   // something is to be kept, or to wait
	filmed  bool   // in words that mean nothing else
	again   string // these were the words
	live    bool   // what was recorded happens only once
	waits   bool   // the film is a sample, or another one is still to come
	tidies  bool   // the user wants room on the disk, and an agent looks at everything
}

const events = `(?:网课|典礼|年会|答辩|发布会|演讲|讲座|面试|比赛|演出|彩排|路演|宣讲|开幕|闭幕|峰会|沙龙)`

// someday is a time that is still to come.
const someday = `\b(?:next (?:week|month|year)|(?:in|by|for|until|before) (?:january|february|march|april|may|june|july|august|september|october|november|december)|at some point|some ?day)\b`

// errand is how long a message is that asks for something new, in letters.
const errand = 1000

var (
	pleased = regexp.MustCompile(`好|谢|可以|行|棒|不错|赞|完美|没问题|收到|辛苦|满意|嗯|收工|搞定|[发传]了|上传|发布|👍|\b(?:ok(?:ay)?|thanks?|thank you|great|good|nice|perfect|love|lovely|awesome|excellent|cool|done|works|uploaded|published|shipped|ship it)\b`)
	fine    = strings.NewReplacer("不错", "好", "没问题", "好", "先这样", "", "就这样", "", "先到这", "", "不用了", "", "不客气", "", "不用谢", "", "no problem", "ok")
	// But something is still to be done, or asked.
	but     = regexp.MustCompile(`[?？]|但|不过|就是|只是|[不没吗]|好[小大吵长短慢快糊乱丑暗亮卡怪]|还|再|改|换|加|去掉|调|缺|漏|错|慢|快|如果|要是|先|等|能不能|帮|第|一下|自己|要用|我用|明天|后天|周末|下周|月底|发给|\b(?:but|however|except|though|can you|could you|please|make|change|add|remove|fix|too|instead|also|more|need|want|wait|until|when|if|next|now|i['’]ll|i will|myself|later|tomorrow|weekend|send|not|don['’]?t|isn['’]?t|doesn['’]?t|hmm)\b`)
	speaks  = regexp.MustCompile(`录[像屏制]|录的|[重补]录|视频|影片|片子|片段|原片|成片|短片|长片|样片|素材|镜头|画面|剪|[那这][几一两]?段|第.{1,3}(?:[段版]|条(?:视频|片))|分段|\b(?:videos?|clips?|footage|takes?|raw|recordings?|films?|movies?|shots?|(?:re-?)?(?:cut|edit)s?)\b`)
	footage = regexp.MustCompile(`录[像屏]|录的|[重补]录|视频|影片|片子|原片|成片|短片|长片|样片|片头|片尾|剪辑|配音|\b(?:videos?|footage|recordings?|films?|movies?|clips?|screen ?(?:captures?|casts?))\b`)
	// Words about code and pages that hold one of these.
	unfilmed = regexp.MustCompile(`(?:[那这][几一两]?|第.{1,3}|一)段(?:代码|逻辑|函数|文字|文案|样式|脚本|配置|话|时间)|代码片段|登录|目录|记录|附录|收录|弹出|退出|输出|跳出|出现|出错|\btakes? (?:a look|care|place|effect)\b|\bedit the\b`)
	// In the conversation a film was made in, these are about the film, as far as
	// anybody can tell.
	sounds = regexp.MustCompile(`开头|结尾|开场|收尾|字幕|配乐|音乐|音效|音频|旁白|解说|声音|音量|人声|杂音|噪音|节奏|转场|过渡|封面|水印|画质|清晰度|分辨率|帧率|[横竖][屏版]|字[太号体小大]|二维码|不好[看听]|难[看听]|效果不|[\d一二两三四五六七八九十半] ?(?:秒|分钟)的|\b(?:9:16|16:9|3:4|4:3)|\b\d+[ -]?(?:s|sec(?:ond)?s?|min(?:ute)?s?) (?:version|one|cut)\b|\b(?:logo|captions?|subtitles?|music|soundtrack|sound|audio|voice(?:-?over)?|narration|volume|intro|outro|ending|opening|watermark|thumbnail|pacing|pace|drags?|fps|vertical|horizontal)\b`)
	// "标题怎么写？" wants an answer and no more, but "怎么这么慢" is a complaint.
	learns = regexp.MustCompile(`怎么|如何|为什么|为啥|什么|啥|哪|多少|有几|是不是|有没有|\b(?:how|what|why|where|which|who|when|is there|are there|does|did)\b`)
	alters = regexp.MustCompile(`(?:怎么|为什么|为啥|咋)(?:这么|那么|还|又|没|不|会)|(?:去掉|[改换加减删调弄搞缩剪](?:[^了载密速用]|$))|[短长快慢大小高低亮暗多少早晚轻重]一?[点些]|\b(?:make|change|add|remove|fix|cut|longer|shorter|faster|slower|bigger|smaller|larger|better|more|less|too)\b`)
	again  = regexp.MustCompile(`上次|上回|之前|以前|先前|昨天|前天|前几天|那[个条段次几些]|重新?剪|再剪|再(?:出|做|来)|[英中日竖横短长新]\S{0,2}版|\b(?:last|previous|earlier|that|those|again|re-?cut|re-?edit|another version)\b`)
	live   = regexp.MustCompile(`我来(?:讲|说|玩|操作|打|唱|跳|演|弹|按|示范)|录我|直播|会议|开会|采访|访谈|讲课|上课|婚礼|` +
		// These are also what a film may be made for.
		`(?:今[天晚早]|明[天晚早]|后天|上午|中午|下午|晚上|点)[^，。\n]{0,8}` + events + `|` + events + `[^，。\n]{0,3}录|录[^，。\n]{0,4}` + events + `|(?:[\d二两三四五六七八九十]点半?|[:：]\d\d|[今明]晚|[上下]午|明天|后天|周[一二三四五六日末])的[^，。\n]{0,15}录(?:下来|一下|制)|\brecord\b[^.\n]{0,20}\b(?:tonight|tomorrow|this (?:morning|afternoon|evening))['’]s\b|\brecord[^.\n]{0,30}\b(?:keynote|speech|talk|defen[cs]e|lecture|presentation|ceremony|concert|rehearsal|match)\b|\b(?:meeting|interview|live ?stream|webinar|wedding|record me|i(?:['’]ll| will) (?:play|talk|present|speak|perform|sing|teach))\b`)
	waits = regexp.MustCompile(`样片|样稿|小样|初版|初稿|粗剪|试剪|草稿|(?:没问题|确认|同意|满意|通过)[^，。\n]{0,6}(?:后|的话|再)|[还尚][没未]剪|待剪|这是第一版|先[出做剪]了?[^，。\n]{0,6}(?:版|demo)|看看?方向|(?:明天|后天|周末|下周|月底|下个?月|年[后底]|过完年|明年|改天|有空|回头|晚点|稍后|之后|以后|下次|下一[集条期])[^，。\n]{0,8}(?:剪|做|合成|拼|出)|[一二三四五六七八九十\d]月(?:份|底|初|中)?[^，。\n]{0,8}(?:放|再|才|要[用发放])|` + someday + `[^.\n]{0,40}\b(?:version|cut|edit|video|film|clip)|\b(?:version|cut|edit|video|film|clip|one)\b[^.\n]{0,60}` + someday + `|\b(?:rough cut|first cut|first version|draft|sample (?:film|video|cut|clip)|once you|waiting for|before i (?:cut|make|render))\b`)
	// What is put off is the film, and not a page.
	cuts = regexp.MustCompile(`[剪拼版]|合成|\b(?:version|cut)\b`)
	// Whoever says yes to that wants another one.
	offer = regexp.MustCompile(`要不要|[需想]要我|要我|\b(?:would you like|do you want|want me to|shall i|should i)\b`)
	// Some of it is still to be made.
	unfinished = regexp.MustCompile(`等[^，。\n]{1,12}(?:好|到|定|完|了|后)[^，。\n]{0,4}(?:再|接着|继续)|(?:以后|之后)再[录拍剪补]|\b(?:re-?)?(?:record|do|shoot|another|one more)\b[^.\n]{0,40}\b(?:once|after|when)\b|\b(?:once|after|when)\b[^.\n]{0,40}\b(?:re-?)?(?:record|shoot)\b`)
	// The takes are asked for as well.
	apiece = regexp.MustCompile(`(?:原片|素材|片段|原始|分段|[那这]几[段条个])[^，。\n]{0,10}(?:发给|要用|用得|有用|给我)|单[独条段]|每[一]?[段个条][^，。\n]{0,4}(?:也|都要|给|留|一份)|我?自己[^，。\n]{0,6}(?:剪|用)|\b(?:each (?:clip|take|one)|separately|individual(?:ly)?|my own|uncut)\b|\bi(?:['’]ll| will| need| want)\b[^.\n]{0,30}\b(?:raw|takes?|clips?|footage|recordings?)\b`)
	tidies = regexp.MustCompile(`空间|体积|占用|占[^，。\n]{0,6}地方|gitignore|盘[^，。\n]{0,4}满|瘦身|清理|清空|垃圾|腾|\bdisk\b|\bspace\b|\b(?:largest|biggest) (?:files?|folders?|director)|\b(?:project|folder|repo|disk|drive)\b[^.\n]{0,20}\b(?:big|large|huge|size)\b|\bclean(?:ing)?[ -]?up\b`)
	// Where passing files go is an order for the agent, and no word about what is there.
	passes = regexp.MustCompile(`临时(?:文件|产物)(?:[^夹]|$)|中间(?:文件|产物)|\b(?:temp|temporary|scratch|intermediate) files?\b`)
	// To clear a noise, or a sentence, is to work with them.
	remake = regexp.MustCompile(`重新?[剪出做录]|再[出做来剪录]|出一版|导出|渲染|噪声|\b(?:re-?)?(?:render|export)|\bnoise\b`)
	// Said of the film, whatever it is that has to stay, or that somebody waits for.
	lasting = regexp.MustCompile(`(?:别|不要|不能|不许|先不|勿)[^，。,\n]{0,3}(?:删|清|扔|丢)|留着|先留|留下|还有用|还[要会能得]用|用得[上到着]|会用到|存[好着]|存起来|收好|备份|\b(?:(?:don['’]?t|do not|never) (?:delete|remove|wipe|lose)|h(?:ang|old) on to|somewhere safe)\b`)
	// To want them kept, in words that are about nothing else.
	spared = func() *regexp.Regexp {
		const (
			what = `(?:原始|素材|原片|分段|片段|录[像屏制]|录的|\b(?:takes?|footage|clips?|recordings?|screen ?(?:captures?|casts?))\b)`
			gone = `(?:别|不要|不能|不许|先不|勿)[^，。,\n]{0,3}(?:删|清|扔|丢|[动碰](?:[它，。,！!~\s]|$))|\b(?:don['’]?t|do not|never) (?:delete|remove|wipe|touch)\b`
		)
		return regexp.MustCompile(what + `[^，。,\n]{0,10}(?:` + gone + `|留着|保留|先留|留下|留一|还有用|还[要会能得]用|存好|存着|存起来|收好|备份|用得[上到着]|会用到|\b(?:stay|kept|alone|somewhere safe)\b)|(?:` + gone + `|保留|留着|留下|\b(?:keep|h(?:ang|old) on to)\b)[^，。,\n]{0,12}` + what)
	}()
)

// films listens for all of these. In a long text the same words are about how to
// record.
func (h *hearer) films(v voice, low string) {
	if v != final && (v != user || !h.person) {
		return
	}
	low = unfilmed.ReplaceAllString(simple.Replace(low), " ")
	w := remark{span: span{from: h.now, to: h.now, by: h.id}}
	letters := utf8.RuneCountInString(low)
	if v == final {
		h.latest(func(w *remark) { w.back = question.MatchString(low) && !(w.learns && offer.MatchString(low)) })
		w.waits = waits.MatchString(low)
		h.offers = offer.MatchString(low) && (speaks.MatchString(low) || sounds.MatchString(low) || cuts.MatchString(low))
	} else {
		h.wants = h.wants || material.MatchString(low)
		w.asks, w.there, w.job = true, !h.alone, letters > errand
		w.filmed = footage.MatchString(low)
		w.speaks = w.filmed || speaks.MatchString(low)
		w.sounds = sounds.MatchString(low)
		w.learns, w.alters = letters <= 60 && learns.MatchString(low), alters.MatchString(low)
		w.keeps = lasting.MatchString(low) || unfinished.MatchString(low)
		if letters <= 60 && pleased.MatchString(low) {
			w.pleased = !but.MatchString(fine.Replace(low))
		}
		if h.offers && w.pleased {
			w.pleased, w.speaks = false, true
		}
		h.offers = false
	}
	if v == user && letters <= short {
		h.t.spares = h.t.spares || spared.MatchString(unkept.ReplaceAllString(low, ""))
		w.live, w.waits = live.MatchString(low), waits.MatchString(low) && (w.speaks || w.sounds || cuts.MatchString(low)) || apiece.MatchString(low) || w.speaks && unfinished.MatchString(low)
		w.tidies = (tidies.MatchString(low) || (asking.MatchString(low) || passes.MatchString(low)) && !w.speaks && !w.keeps) && !w.sounds && !remake.MatchString(low)
		w.again = low
	}
	if w != (remark{span: w.span}) {
		h.t.words = append(h.t.words, w)
	}
}

// latest is what the user said last.
func (h *hearer) latest(do func(w *remark)) {
	for i := len(h.t.words) - 1; i >= 0; i-- {
		if w := &h.t.words[i]; w.asks {
			do(w)
			return
		}
	}
}
