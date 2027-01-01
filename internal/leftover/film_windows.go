package leftover

import (
	"strings"
	"unicode"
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
	looked  bool   // the agent ran something then, or read or changed it
	back    bool   // it had a question in return, or left it for later
	replied bool   // it said something in the end
	echo    bool   // that was about a film, whatever the user called it
	kept    bool   // and said that the takes are there, or stay there
	did     bool   // it said that something else is done, whoever did that
	keeps   bool   // something is to be kept, or to wait
	later   bool   // something is put off
	raw     bool   // they spoke of the takes, and asked for nothing
	past    bool   // of those from before
	filmed  bool   // in words that mean nothing else
	text    string // these were the words
	live    bool   // what was recorded happens only once
	event   bool   // the same, or a page is called like that
	waits   bool   // the film is a sample, or another one is still to come
	tidies  bool   // the user wants room on the disk, and an agent looks at everything
	spares  bool   // the takes of a film are to be kept
	clears  bool   // the user spoke of deleting something, or of clearing something up
	tells   bool   // it answers what the agent had asked, and that was about no film, and not whether something may go
	nodded  bool   // the user said something that is no question and no plain praise, and the agent did nothing, and said little
	undone  bool   // the agent did not do one of the things they asked for, and does not say which
	vows    bool   // the agent said that something stays, and did nothing else
	strange bool   // it answered in a language nobody here can read
	unread  bool   // nobody knows what the user said, and text is what the agent answered
	took    *remark
}

// People say things in their own way, and in some no list of words has. An agent
// takes in what they meant, goes by it, and says so in words that hardly differ.
// So each message is judged a second time by what the agent did and answered
// alone, as took has it, with nothing in it of what the user said. What the user
// said then may leave takes alone for longer, and never for less long.

const events = `(?:网课|典礼|年会|答辩|发布会|演讲|讲座|面试|比赛|演出|彩排|路演|宣讲|开幕|闭幕|峰会|沙龙)`

// someday is a time that is still to come.
const someday = `
	\b(?:next (?:week|month|year)|(?:in|by|for|until|before) (?:january|february|march|april|may|june|july
		|august|september|october|november|december)|at some point|some ?day)\b`

// errand is how long a message is that asks for something new, in letters.
const errand = 1000

var (
	pleased = compile(`
		好(?:[^几像多久不歹些]|$)|谢|可以|(?:^|[，。！, 也都还])行(?:[，。！, 吧啊了的]|$)|棒|不错|赞|完美|没问题|收到|辛苦|满意|嗯|收工|搞定|[发传]了|上传|发布|👍
		|\b(?:ok(?:ay)?|thanks?|great|good|nice|perfect|love|lovely|awesome|excellent|cool|done|works
			|uploaded|published|shipped|ship it)\b
	`)
	fine = strings.NewReplacer("不错", "好", "没问题", "好", "先这样", "", "就这样", "", "先到这", "", "不用了", "", "不客气", "", "不用谢", "", "no problem", "ok")
	// But something is still to be done, or asked.
	but = compile(`
		[?？]|晕|刺眼|难受|费劲|吃力|但|不过|就是|只是|[不没吗]|好[小大吵长短慢快糊乱丑暗亮卡怪]|还|再|改|换|加|去掉|调|缺|漏|错|慢|快
		|如果|要是|先|等|能不能|帮|第|一下|自己|要用|我用|明天|后天|周末|下周|月底|发给
		|\b(?:but|however|except|though|can you|could you|please|make|change|add|remove|fix|too|instead|also
			|more|need|want|wait|until|when|if|next|now [a-z]+|i['’]ll|i will|myself|later|tomorrow|weekend|send|not
			|don['’]?t|isn['’]?t|doesn['’]?t|hmm|dizzy|blurry|confus\w+|hard)\b
	`)
	speaks = compile(`
		录[像屏制]|录的|[重补]录|视频|影片|片子|片段|原片|成片|短片|长片|样片|素材|镜头|画面|剪
		|[那这][几一两]?段|第.{1,3}(?:[段版]|条(?:视频|片))|分段
		|\b(?:videos?|clips?|footage|takes?|raw|recordings?|films?|movies?|shots?|(?:re-?)?(?:cut|edit)s?)\b
	`)
	footage = compile(`
		录[像屏]|录的|[重补]录|视频|影片|片子|原片|成片|短片|长片|样片|片头|片尾|剪辑|配音
		|(?:介绍|宣传|教学|教程|演示|培训|说明|预告|广告|纪录|动画)片
		|\b(?:videos?|footage|recordings?|films?|movies?|clips?|trailers?|teasers?|walk-?throughs?|screen ?(?:captures?|casts?))\b
	`)
	// Words about code and pages that hold one of these.
	unfilmed = compile(`
		(?:[那这][几一两]?|第.{1,3}|一)段(?:代码|逻辑|函数|文字|文案|样式|脚本|配置|话|时间)|代码片段|登录|目录
		|记录|附录|收录|弹出|退出|输出|跳出|出现|出错|视频(?:播放器|组件|列表|接口|通话)
		|\btakes? (?:a (?:look|shot at)|care|place|effect|\d|too|so|up|about|over|forever|ages)\b|\bedit the\b
		|\bclip-?path\b|\bcut (?:a (?:release|branch|tag)|v?\d+\.\d)
	`)
	// In the conversation a film was made in, these are about the film, as far as
	// anybody can tell.
	sounds = compile(`
		开头|结尾|开场|收尾|[前后]半[截段]|字幕|配乐|音乐|曲子|特写|音效|音频|旁白|解说|声音|音量|人声|杂音|噪音|节奏|转场|过渡|封面|水印
		|画质|清晰度|分辨率|帧率|[横竖][屏版]|字[太号体小大]|二维码|不好[看听]|难[看听]|效果不
		|[\d一二两三四五六七八九十半] ?(?:秒|分钟)的|\b(?:9:16|16:9|3:4|4:3)
		|\b\d+[ -]?(?:s|sec(?:ond)?s?|min(?:ute)?s?) (?:version|one|cut)\b
		|\b(?:logo|captions?|subtitles?|music|soundtrack|sound|audio|voice(?:-?over)?|narration|volume|intro
			|outro|end card|ending|opening|watermark|thumbnail|pacing|pace|drags?|fps|vertical|horizontal)\b
	`)
	// Of these, pages and programs have some as well.
	common = compile(`
		声音|音量|音频|分辨率|清晰度|封面|水印|二维码|[横竖]屏|字[太号体小大]
		|\b(?:logo|sound|audio|volume|vertical|horizontal|opening|thumbnail)\b
	`)
	// "标题怎么写？" wants an answer and no more, but "怎么这么慢" is a complaint.
	learns = compile(`怎么|如何|为什么|为啥|什么|啥|哪|多[少长久大]|有几|是不是|有没有|\b(?:how|what|why|where|which|who|when|is there|are there|does|did)\b`)
	alters = compile(`
		(?:怎么|为什么|为啥|咋)(?:这么|那么|还|又|没|不|会)|(?:去掉|[改换加减删调弄搞缩剪](?:[^了载密速用]|$))
		|[短长快慢大小高低亮暗多少早晚轻重]一?[点些]|太[短长快慢大小高低亮暗吵乱赶]|[看听]不清|没[看听]清
		|\b(?:make|change|add|remove|fix|cut|longer|shorter|faster|slower|bigger|smaller|larger|better|more|less
			|too)\b
	`)
	again = compile(`
		上次|上回|之前|以前|先前|刚才|刚刚|昨天|前天|前几天|那[个条段次几些]|重新?剪|再剪|再(?:出|做|来)
		|[英中日竖横短长新]\S{0,2}版|\b(?:last|previous|earlier|yesterday|the other day|(?:you|we) made|that|those|again|re-?cut|re-?edit
			|another version)\b
	`)
	live = compile(`
		我来(?:讲|说|玩|操作|打|唱|跳|演|弹|按|示范)|录我|直播|会议|开会|采访|访谈|讲课|上课|婚礼|
	` + // these are also what a film may be made for
		`(?:今[天晚早]|明[天晚早]|后天|上午|中午|下午|晚上|点)[^，。\n]{0,8}` + events + `|` + events + `[^，。\n]{0,3}录|录[^，。\n]{0,4}` + events + `
			|(?:[\d二两三四五六七八九十]点半?|[:：]\d\d|[今明]晚|[上下]午|明天|后天
				|周[一二三四五六日末])的[^，。\n]{0,15}录(?:下来|一下|制)
			|\brecord\b[^.\n]{0,20}\b(?:tonight|tomorrow|this (?:morning|afternoon|evening))['’]s\b
			|\brecord[^.\n]{0,30}\b(?:keynote|speech|talk|defen[cs]e|lecture|presentation|ceremony|concert
				|rehearsal|match)\b|\b(?:meeting|interview|live ?stream|webinar|wedding|record me
				|i(?:['’]ll| will) (?:play|talk|present|speak|perform|sing|teach))\b
		`)
	// A page is called like what happens there, and a film is made to be shown there.
	staged = compile(`
		(直播|会议|采访|访谈|面试|比赛|网课|讲座)[”"」]?(?:那个|这个|的)?(?:页|间|室|模块|功能|系统|后台|平台|列表|界面|软件|小程序)
		|(?:会议|开会|会上)[^，。\n录]{0,3}(?:用|放|播|看|展示)
		|` + events + `要?在?(?:上|里|现场|台上)?(?:要用|用的|放|播|展示)
		|\bfor (?:[a-z']+ ){0,3}meeting\b(?: (?:this|on) \w+| tonight| tomorrow)?
		|\b(webinar|meeting|interview|live ?stream)s? (?:page|room|screen|module|feature|dashboard|scheduler|booking|tool|app)\b
	`)
	// What is there at that time only, or will be gone.
	once = compile(`
		点[^。\n]{0,15}(?:切|割接|上线|开服|开抢|停机|下线)[^。\n]{0,40}录
		|(?:下线|关停|停服|停用|停机|拆[掉除]?|搬走|改版|报废|关掉)之?前[^。\n]{0,40}录
		|(?:最后一[次天晚]|难得|好不容易)[^。\n]{0,40}录
		|录[^。\n]{0,40}(?:最后一[次天晚]|难得|以后就没了)|录不[到了]|趁[^。\n]{0,40}录
		|(?:今晚|今天|[上下]午|待会|等会|马上|凌晨|点)[^。\n]{0,60}(?:录着|开着录|从头录|录到|[全都]录|一直录|全程)
		|(?:月底|今晚|明[天晚早]|周[一二三四五六日末]|马上|就要|快要)[^。\n]{0,10}(?:关|下线|停|拆|搬|下架|没了)[^\n]{0,60}录
		|\b(?:tonight|midnight|this (?:morning|afternoon|evening)|right now|at \d{1,2}(?::\d\d)?|in \d+ min\w*)\b[^\n]{0,100}\b(?:record|capture)
		|\b(?:record|capture)[^\n]{0,80}\b(?:(?:first|whole|entire) (?:hour|session)|keep (?:recording|going))\b
		|\bwon['’]?t (?:do|be|happen) (?:another|again|back)\b
		|\bwill be live\b|\b(?:unplugg\w+|the plug on|shut(?:ting)? down|decommission\w*|(?:switch|turn)(?:ed|ing)? off|wip(?:ed|ing)|retir(?:ed|ing)
			|goes away|last (?:day|chance|time)|plug (?:pulled|out))\b[^\n]{0,150}\b(?:record|film)
		|\brecord\b[^\n]{0,80}\b(?:cut-?over|go-?live|fail-?over|switch-?over|only (?:happens )?once
			|before (?:it|they)[^.\n]{0,15}(?:gone|goes|shut|wiped?|retired?|switch\w*))\b
	`)
	waits = compile(`
		样片|样稿|小样|初版|初稿|粗剪|试剪|草稿|(?:没问题|确认|同意|满意|通过)[^，。\n]{0,6}(?:后|的话|再)
		|[还尚][没未]剪|待剪|这是第一版|先[出做剪]了?[^，。\n]{0,6}(?:版|demo)|看看?方向
		|(?:明天|后天|周末|下周|月底|下个?月|年[后底]|过完年|明年|改天|有空|回头|晚点|稍后|之后|以后|下次
			|下一[集条期])[^，。\n]{0,8}(?:剪|做|合成|拼|出|[给发]你)
		|[一二三四五六七八九十\d]月[^，。\n]{0,8}(?:放|再|才|要[用发])|
	` + someday + `
		[^.\n]{0,40}\b(?:version|cut|edit|video|film|clip)
		|\b(?:version|cut|edit|video|film|clip|one|i['’]ll|i will)\b[^.\n]{0,60}
	` + someday + `
		|\b(?:rough cut|first cut|first version|draft|sample (?:film|video|cut|clip)|once you|waiting for
			|before i (?:cut|make|render))\b
	`)
	// What is put off is the film, and not a page.
	cuts = compile(`[剪拼版]|合成|\b(?:version|cut)\b`)
	// Words an agent has for what it does with a film, or for what is in it. Pages
	// and programs have some of them, too, so they count where nothing else was done.
	craft = compile(`
		旁白|配音|音乐|曲子|字幕|片[头尾]|特写|开场|开头|结尾|收尾|画面|镜头|打码|马赛克|转场|淡[入出]|倍速|定格|素材|底片|成片|视频
		|录[屏像制]|[重补]录|重新?[剪拼]|剪(?:辑|短|掉|好|进)|导出|重新合成|时长|总长|[\d一二两三四五六七八九十半] ?多?[秒帧]|[前后]半[截段]
		|\b[0-4]:\d\d\b|\d{3,4} ?[x×] ?\d{3,4}|\b(?:1080|720)p\b|\bh\.?26[45]\b|\b\d+(?:\.\d+)?x\b
		|\b(?:fps|mp4|mov|webm|videos?|footage|clips?|takes|scenes?|captions?|subtitles?|voice-?over|narration
			|blur(?:red)?|end card|time-?lapse|walk-?through|demo|(?:re-?)?record(?:ed|ings?)|re-?(?:record|captured?|cut)|(?:can|to|we|i) record
			|captures?|outro|ending|\d+ seconds)\b
	`)
	// It is done as soon as the user says so, or something else is there.
	awaits = compile(`
		你(?:点头|同意|定|确认|说一声|发话|选|看)|(?:要|需要|想要?)的话|告诉我|[发给]我|确认|稍后|记下|[再后]来?(?:处理|弄|改|换|做|录|剪)
		|还没(?:动|改|做|弄)|需要|麻烦[你您发]|等[^，。\n]{1,15}(?:再|后|了|到)
		|\b(?:let me know|say the word|just say|if you(?:['’]d)? (?:like|want)|(?:once|when|whenever|after) (?:you|the|we|it|that)|i can|i['’]ll
			|shall i|not yet|haven['’]?t|parked|on hold|should need|need to)\b
	`)
	// What it was asked for by a number, and did not do.
	undone = compile(`
		第 ?[\d一二三四五六七八九十]+ ?[条个点项件][^，。\n]{0,6}(?:没|未|先不|稍后|另外)
		|还没(?:有|来得及)?[动做改弄换修加碰剪处开]|没来得及|没顾上|尚未|还差|❌
		|\b(?:haven['’]?t|have not|did(?:n['’]?t| not)) (?:\w+ )?(?:touch(?:ed)?|do|done|get|got|start(?:ed)?|changed?)\b
		|\bnot (?:done|started|touched|changed)\b|\bskipped\b
		|\b(?:(?:item|number|point) \d+|the (?:first|second|third|last) (?:one|item|point))[^.\n]{0,12}\b(?:not|still|open|wait|later|left)\b
	`)
	// What it says to thanks.
	closes = compile(`不客气|不用谢|随时|高兴|辛苦|\b(?:welcome|glad|happy|any ?time|no problem)\b`)
	// And to somebody who has no wish left, whatever they said.
	parts   = compile(`顺利|定稿|有(?:别的|事|需要|问题)[^，。\n]{0,3}[叫找喊]|\b(?:good luck|all the best|enjoy)\b`)
	weighed = compile(`\d ?(?:[mgt]i?b\b|兆)`) // how large something is, if that is worth a word
	// That something stays, whatever it is.
	vows = compile(`不会?[动删清碰扔]|[留放收存备]着|留好|保留|原样|\b(?:keep|stays?|leave|safe|untouched|alone|won['’]?t (?:touch|delete|remove)|hang on to|hold on to)\b`)
	// Words hardly any English text does without, and no other language has.
	english  = compile(`\b(?:the|and|you|your|with|that|this|from|have|they|it|not|when|which|would|then|each|only|into|its|there|first|before|after|both)\b`)
	thoseFew = compile(`[那这][几两三四五六\d] ?段`)
	finished = compile(`
		[改修加补换调做弄删去接配](?:好|完|掉|上|成)?了|已(?:经)?[改修加补换调做弄删去接配]
		|\b(?:fixed|added|done|renamed|updated|removed|changed|bumped|merged|now)\b
	`)
	// It waits for the user, and not for something to come.
	yours = compile(`等你|\b(?:once|when|after) you\b`)
	// To put something off.
	puts = compile(`
		到时候?|再说|过几天|年后|明年|改天|回头|下次|等[^，。\n]{1,20}(?:再|后|了|到|完|回来)|[^，。\n]{2,12}[后了完]再
		|(?:明天|后天|周末|下周|下个?月|礼拜.|周[一二三四五六日])[^，。\n]{0,10}(?:再|接着|继续|给|弄|改)
		|还差|先(?:不|放)[^，。\n]{0,6}(?:弄|剪|改|做|动)|不弄了
		|\b(?:once|until|not (?:this|touching)|waiting (?:on|for)|when (?:it|they|we|you)|for now|next (?:week|month|year)
			|after (?:the|that)|come back to|on hold|hold off|park(?:ed)?|is next)\b
	`)
	// Whoever says yes to that wants another one.
	offer = compile(`要不要|[需想]要我|要我|\b(?:would you like|do you want|want me to|shall i|should i)\b`)
	// Some of it is still to be made.
	unfinished = compile(`
		等[^，。\n]{1,12}(?:好|到|定|完|了|后)[^，。\n]{0,4}(?:再|接着|继续)|(?:以后|之后)再[录拍剪补]
		|\b(?:re-?)?(?:record|do|shoot|another|one more)\b[^.\n]{0,40}\b(?:once|after|when)\b
		|\b(?:once|after|when)\b[^.\n]{0,40}\b(?:re-?)?(?:record|shoot)\b
	`)
	// The takes are asked for as well.
	apiece = compile(`
		(?:原片|素材|片段|原始|分段|[那这]几[段条个])[^，。\n]{0,10}(?:发给|要用|用得|有用|给我)|单[独条段]
		|每[一]?[段个条][^，。\n]{0,4}(?:也|都要|给|留|一份)|我?自己[^，。\n]{0,6}(?:剪|用)
		|\b(?:each (?:clip|take|one)|separately|individual(?:ly)?|my own|uncut)\b
		|\bi(?:['’]ll| will| might| may| need| want)\b[^.\n]{0,30}\b(?:raw|takes?|clips?|footage|recordings?)\b
	`)
	// Recorded one by one, to be put together.
	joins = compile(`
		(?:单独|分别|单条|一段段)[^。\n要份发给留]{0,20}(?:再|然后|最后|之后)[^，。\n]{0,8}(?:拼|合|剪|连|接)
		|\b(?:separately|individually|one by one)\b[^.\n]{0,20}\b(?:then|and)\b[^.\n]{0,12}
			\b(?:join|merge|combine|stitch|put|splice|edit|cut)
	`)
	// The takes themselves, and not the film.
	raws = compile(`
		素材|原片|底片|毛片|没剪过的|片段|录[像屏]|录的|录下来的|原始(?:录|视频|文件|画面)
		|\b(?:raw|footage|takes|recordings|captures?|screen ?(?:captures?|casts?|caps?)|originals|uncut|source clips
			|mp4s?|webm|(?:you|we) recorded)\b
	`)
	// The same next to a word that something is to stay.
	taken = compile(`录(?:好|完|过|下|出)?来?了?[的个]`)
	// An agent says that they are there, or that it leaves them alone.
	stock = func() *pattern {
		const (
			what = `(?:素材|原片|底片|毛片|片段|分段|录[像屏]|录的|原始(?:录|视频|文件)|(?:\d|[那这][几两三四五六]) ?[段条]|mp4
				|\b(?:raw|footage|takes?|clips|recordings|captures?|screen ?caps?|originals|uncut|webm)\b)`
			stay = `(?:都还?在|还在|不[动删清碰]|不会[动删清碰]|没有?(?:动|删|清|改动|任何改动|缺)|留着|先留|保留|原样|原处|放着|存着
				|是?齐的|备份|一共|\b(?:leav(?:e|ing)|left|keep(?:ing)?|kept|stays?|safe|alone|still|untouched
				|not (?:touch|delete|remove)|won['’]?t (?:touch|delete|remove)|zipped|copied|are in|re in)\b)`
			near = `[^。.\n]{0,16}`
		)
		return compile(what + near + stay + `|` + stay + near + what)
	}()
	tidies = compile(`
		空间|体积|占用|占[^，。\n]{0,6}地方|gitignore|盘[^，。\n]{0,4}(?:满|报警|不够|红)|按大小|瘦身|清理|清空|垃圾|腾|\bdisk\b
		|\b(?:temp|tmp) ?(?:现在|一共|总共|目录|文件夹)*多大|\bspace\b|\b(?:largest|biggest) (?:files?|folders?|director)
		|\b(?:project|folder|repo|drive)\b[^.\n]{0,20}\b(?:big|large|huge|size)\b|\bclean(?:ing)?[ -]?up\b
	`)
	// Where passing files go is an order for the agent, and no word about what is there.
	passes = compile(`临时(?:文件|产物)(?:[^夹]|$)|中间(?:文件|产物)|\b(?:temp|temporary|scratch|intermediate) files?\b`)
	// To clear a noise, or a sentence, is to work with them.
	remake = compile(`重新?[剪出做录]|再[出做来剪录]|出一版|导出|渲染|噪声|\b(?:re-?)?(?:render|export)|\bnoise\b`)
	// Said of the film, whatever it is that has to stay, or that somebody waits for.
	lasting = compile(`
		(?:别|不要|不能|不许|先不|勿)[^，。,\n]{0,3}(?:删|清|扔|丢)|备份
		|别手快|都别动|备查|看完再|留好|\boff limits\b|\b(?:don['’]?t|do not|never|nobody) (?:delete|remove|wipe|lose|touch)\b
		|\bstay put\b|\bstick around\b|\b(?:might|may|could) reuse\b|\bnot done with\b|` + staying)
	// All may go but these.
	exempt = compile(`
		除了?[^，。\n]{0,15}(?:素材|原片|片段|录[像屏]|录的)
		|\b(?:except|but not|apart from)\b[^.\n]{0,40}\b(?:recorded|recordings|footage|takes|clips|raw)\b
	`)
	// To want them kept, in words that are about nothing else.
	spared = func() *pattern {
		const (
			what = `(?:原始|素材|原片|底片|毛片|没剪过的|分段|片段|录[像屏制]|录的|mp4
				|\b(?:takes?|footage|clips?|recordings?|screen ?(?:captures?|casts?)|originals|uncut|webm)\b)`
			not  = `(?:别|不要|不能|不许|先不|勿)[^，。,\n]{0,3}`
			gone = not + `(?:删|清|扔|丢|[动碰][它，。,！!~\s])|\b(?:don['’]?t|do not|never) (?:delete|remove|wipe|touch)\b`
		)
		return compile(what + `[^，。,\n]{0,10}(?:` + gone + `|` + not + `[动碰]$|留一|备份|先放着|\b(?:stay|(?:should be )?kept|alone)\b|` + staying + `)
			|(?:` + gone + `|\bkeep\b|` + staying + `)[^，。,\n]{0,12}` + what)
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
		h.latest(func(w *remark) { w.answered(low) })
		w.waits, w.later = waits.MatchString(low), unfinished.MatchString(low)
		film := speaks.MatchString(low) || sounds.MatchString(low) || cuts.MatchString(low)
		h.offers = offer.MatchString(low) && film
		h.asked = question.MatchString(low[strings.LastIndexAny(strings.TrimRight(low, " \n?？"), "\n。！；.!;")+1:]) && !speaks.MatchString(low) &&
			!sounds.MatchString(common.ReplaceAllString(low, " ")) && !craft.MatchString(low) && !asking.MatchString(low)
	} else {
		h.wants = h.wants || material.MatchString(low)
		w.asks, w.there, w.job = true, !h.alone, letters > errand
		w.filmed = footage.MatchString(low)
		w.speaks = w.filmed || speaks.MatchString(low)
		w.sounds = sounds.MatchString(low)
		w.learns, w.alters = letters <= 60 && learns.MatchString(low), alters.MatchString(low)
		w.keeps = lasting.MatchString(low) || unfinished.MatchString(low)
		w.later = puts.MatchString(low)
		if letters <= 60 && pleased.MatchString(low) {
			w.pleased = !w.keeps && !but.MatchString(fine.Replace(low))
		}
		if h.offers && w.pleased {
			w.pleased, w.speaks = false, true
		}
		w.tells = h.asked && letters <= 60
		h.offers, h.asked = false, false
	}
	if v == user && letters <= short {
		w.spares = spared.MatchString(unkept.ReplaceAllString(low, "")) || asking.MatchString(low) && exempt.MatchString(low)
		page := pages(low)
		w.live, w.event = live.MatchString(page) || once.MatchString(page), live.MatchString(low) || once.MatchString(low)
		w.waits = waits.MatchString(low) && (w.speaks || w.sounds || cuts.MatchString(low)) || apiece.MatchString(joins.ReplaceAllString(low, " ")) || w.speaks && unfinished.MatchString(low)
		w.tidies = (tidies.MatchString(low) || passes.MatchString(low) && !w.speaks && !w.keeps) && !w.sounds && !remake.MatchString(low)
		// "看不清" has the word for it as well, so what the agent does has to tell.
		w.clears = !w.tidies && asking.MatchString(low) && !w.speaks && !w.keeps && !w.sounds && !remake.MatchString(low)
		w.text = low
		w.raw, w.past = mentions(low)
	}
	if v == user {
		w.took = &remark{span: w.span, asks: true, there: w.there, unread: true, tells: w.tells}
	}
	if w != (remark{span: w.span}) {
		h.t.words = append(h.t.words, w)
	}
}

// pages leaves out what is called like an event and is a page.
func pages(low string) string {
	return staged.ReplaceAllString(low, " ")
}

// answered hears what the agent said in the end. It often tells what the user
// meant, where their own words do not.
func (w *remark) answered(low string) {
	letters := utf8.RuneCountInString(low)
	said := paths.ReplaceAllString(low, " ") // the name of a file is no word for it
	asks, offers := question.MatchString(low), offer.MatchString(low)
	w.took.answers(low)
	w.tidies, w.replied = w.tidies || w.clears && w.took.tidies, true
	// One word may mean anything, and in a long answer any word turns up.
	hits := len(craft.FindAllStringIndex(said, -1))
	film := w.speaks || w.sounds || craft.MatchString(w.text) || again.MatchString(w.text)
	w.echo = (hits > 1 || hits > 0 && film) && hits*150 >= letters-150
	w.back = asks && !(w.learns && offers) || (w.echo || w.speaks || w.sounds || !w.looked && w.alters) && awaits.MatchString(said)
	w.later = w.later || w.echo && letters <= short && puts.MatchString(yours.ReplaceAllString(said, " "))
	w.did = !w.speaks && !w.sounds && !w.echo && !asks && finished.MatchString(said)
	// What it says of takes may be about others, if the user did not ask for them.
	about := !w.looked || raws.MatchString(w.text) || w.keeps && again.MatchString(w.text)
	w.kept = stock.MatchString(low) && w.text != "" && (w.raw || letters <= short && about)
	// "好几秒" is no praise if the agent asks what to do about it.
	// Nor is "群里发了，有两个家长说看得头晕", if it says how to cut it instead.
	more := utf8.RuneCountInString(pleased.ReplaceAllString(w.text, "")) > 8 && awaits.MatchString(said)
	w.pleased = w.pleased && !(w.echo && (asks && !offers || more))
	if w.looked && !w.speaks && !w.echo && !sounds.MatchString(said) {
		// It worked on something, and that was no film.
		w.sounds = sounds.MatchString(common.ReplaceAllString(w.text, " "))
	}
	// Thanks, a question that was answered, and what is to be another way about the film,
	// are understood. "Can they stay?" and "sure." is no such answer.
	rest := strings.IndexFunc(pleased.ReplaceAllString(w.text, ""), unicode.IsLetter)
	thanks := w.pleased && rest < 0 || w.took.pleased && (w.pleased || parts.MatchString(low)) && !alters.MatchString(low)
	known := w.learns || w.tells || len(low) > nod && question.MatchString(w.text) || w.alters && (w.speaks || w.sounds)
	w.nodded = letters > 0 && letters <= 150 && !w.looked && !w.took.tidies && !thanks && !known
}

// strange says that a text is in neither of the languages the patterns are for.
func strange(low string) bool {
	han, other := 0, 0
	for _, r := range low {
		if unicode.Is(unicode.Han, r) {
			han++
		} else if unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) {
			other++
		}
	}
	return other > 4 && other*5 > han || han == 0 && len(wording.FindAllString(low, 6)) > 5 && !english.MatchString(low) && !finished.MatchString(low)
}

// alone is a message by what the agent made of it.
func (w remark) alone() remark {
	out := *w.took
	out.span = w.span
	return out
}

// answers hears the same where nobody knows what the user said.
func (w *remark) answers(low string) {
	letters, said := utf8.RuneCountInString(low), paths.ReplaceAllString(low, " ")
	hits, asks := len(craft.FindAllStringIndex(said, -1)), question.MatchString(low)
	about := hits > 0 && hits*150 >= letters-150
	w.replied = true
	w.echo, w.sounds = about && hits > 1 || echoes(said), about && hits == 1
	w.learns = !about && !w.echo && len(low) > nod && !awaits.MatchString(said) // it told them something, and that was about no film
	w.back = asks && !(w.learns && offer.MatchString(low)) || about && awaits.MatchString(said)
	w.undone = undone.MatchString(said)
	w.later = w.echo && letters <= short && puts.MatchString(yours.ReplaceAllString(said, " "))
	w.vows, w.strange = letters <= 60 && vows.MatchString(low), strange(said)
	w.did = !w.back && finished.MatchString(said) // and if that was the film, a new one is there
	w.tidies = w.tidies || weighed.MatchString(low) && (mayGo.MatchString(low) || len(weighed.FindAllString(low, 2)) > 1)
	w.kept = !w.tidies && letters <= short && stock.MatchString(low) && (raws.MatchString(low) || thoseFew.MatchString(low))
	if letters <= short {
		w.text = low
	}
	w.pleased = !about && !asks && letters <= 60 && (closes.MatchString(low) || parts.MatchString(low))
}

// echoes says that a paragraph of an answer asks something about a film, however long
// the rest is about something else.
func echoes(said string) bool {
	for line := range strings.Lines(said) {
		if hits := len(craft.FindAllStringIndex(line, -1)); hits > 1 && hits*150 >= utf8.RuneCountInString(line)-150 && question.MatchString(line) {
			return true
		}
	}
	return false
}

// nod is how long an answer is that tells nothing, such as "好的，记下了。", in bytes:
// as many of them say less in English.
const nod = 24

// mentions says that a sentence is about the takes, and asks for nothing: what
// it wants of them has other words than those that are listened for. past means
// that it is about those there were before.
func mentions(low string) (raw, past bool) {
	for _, line := range strings.Split(low, "\n") {
		for _, s := range sentences(line) {
			if raws.MatchString(s) && !alters.MatchString(s) && !learns.MatchString(s) && !remake.MatchString(s) && !cuts.MatchString(s) && !asking.MatchString(s) && !question.MatchString(s) {
				raw, past = true, past || again.MatchString(s)
			}
		}
	}
	return raw, past
}

// latest is what the user said last.
func (h *hearer) latest(do func(w *remark)) {
	for i := len(h.t.words) - 1; i >= 0; i-- {
		if w := &h.t.words[i]; w.asks {
			do(w)
			w.took.looked = w.looked
			return
		}
	}
}
