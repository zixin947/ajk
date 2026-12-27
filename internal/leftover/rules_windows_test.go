package leftover

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

// plot is a project in mind only. Six days ago an agent recorded three takes and
// made a film of them in one turn, and the user went on with it for five days.
// Every test changes one thing, and only that may make the difference.
type plot struct {
	*scene
	takes, film *node
	began, now  int64
}

const minute = int64(60)

func newPlot() *plot {
	p := &plot{scene: &scene{tree: &tree{root: `C:\p`, low: "c:/p/", top: &node{name: "p", dir: true}}, homes: map[int]string{1: "c:/p/"}}, began: 1_800_000_000}
	p.now = p.at(6, 60)
	for i := range 3 {
		p.put(fmt.Sprintf("temp/takes/0%d.mp4", i+1), 100e6, p.began+minute*int64(1+i))
	}
	p.takes = p.top.down("temp/takes")
	p.takes.said = []mention{{voice: command, session: 1, at: p.began + minute, exact: true}}
	p.film = p.put("成片/a.mp4", 90e6, p.began+20*minute)
	p.film.said = []mention{{voice: command, session: 1, at: p.began + 20*minute, exact: true}, {voice: shared, session: 1, at: p.began + 29*minute, exact: true}, {voice: final, session: 1, at: p.began + 29*minute, exact: true}}
	p.turns = []span{{from: p.began, to: p.began + 30*minute, by: 1}}
	for d := range int64(5) {
		p.words = append(p.words, remark{span: span{from: p.began + (d+1)*day, to: p.began + (d+1)*day + minute, by: 1}, there: true})
	}
	return p
}

// put adds a file an agent made, with the folders it is in.
func (p *plot) put(path string, bytes, born int64) *node {
	in := p.top
	parts := strings.Split(path, "/")
	for i, name := range parts {
		k := in.kids[name]
		if k == nil {
			k = &node{name: name, parent: in, dir: i < len(parts)-1, born: born}
			if in.kids == nil {
				in.kids = map[string]*node{}
			}
			in.kids[name] = k
		}
		in = k
	}
	for d := in; d != nil; d = d.parent {
		if d.files == 0 || born < d.first {
			d.first = born
		}
		d.bytes, d.files, d.made = d.bytes+bytes, d.files+1, d.made+bytes
		d.last, d.write = max(d.last, born), max(d.write, born)
		d.kinds[kindOf(in.name)] += bytes
	}
	return in
}

// at is some time of a day, in minutes, counted from when it began.
func (p *plot) at(days, minutes int64) int64 { return p.began + days*day + minutes*minute }

// say adds what the user said, and what the agent made of it.
func (p *plot) say(w remark) {
	if w.asks && w.took == nil {
		w.took = &remark{asks: true, there: w.there, unread: true, looked: w.looked, back: w.back, replied: w.replied, echo: w.echo, kept: w.kept, did: w.did, tidies: w.tidies, learns: w.learns || w.job || w.pleased}
	}
	p.words = append(p.words, w)
}

// said is something the user said to a session, that took a minute.
func (p *plot) said(by int, at int64) remark {
	return remark{span: span{from: at, to: at + minute, by: by}, asks: true, there: true}
}

func (p *plot) uses(at int64, by int) {
	p.takes.uses = append(p.takes.uses, use{at: at, by: by, sure: true})
}

func (p *plot) script(m mention) *node {
	k := p.put("make.py", 100, p.began)
	k.said = append(k.said, m)
	p.ties = append(p.ties, tie{k, p.takes.kids["01.mp4"]})
	return k
}

// filmed makes the film in a second turn, some minutes after the first began.
func (p *plot) filmed(minutes int64) {
	at := p.at(0, minutes)
	p.turns = append(p.turns, span{from: at - 10*minute, to: at + 20*minute, by: 1})
	p.film.born, p.film.write = at, at
	for i := range p.film.said {
		p.film.said[i].at = at + minute
	}
}

func (p *plot) result() string {
	c, ok := p.served(p.takes, p.films(), p.now)
	switch {
	case !ok:
		return "hidden"
	case c.undone:
		return "undone"
	case c.enough:
		return "ticked"
	case c.why != "" && c.why != "asked":
		return c.why
	}
	return "listed"
}

func TestOneThingAtATime(t *testing.T) {
	testenv.Home(t)
	for _, c := range []struct {
		name, want string
		do         func(p *plot)
	}{
		{"as it was", "ticked", func(p *plot) {}},
		{"two days later", "listed", func(p *plot) { p.now = p.at(2, 60) }},
		{"five hours later", "hidden", func(p *plot) { p.now = p.at(0, 5*60) }},

		// What they are.
		{"a report shows one", "hidden", func(p *plot) { p.takes.cited = 1 }},
		{"something else names one", "hidden", func(p *plot) { p.takes.away = 1 }},
		{"an agent spoke of it just now", "hidden", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: told, session: 1, at: p.now - 30*minute})
		}},
		{"or a while ago", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: told, session: 1, at: p.now - 90*minute})
		}},
		{"the user told of it", "hidden", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: shared, session: 1, at: p.at(1, 0), user: true})
		}},
		{"the user told another one of it", "hidden", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: shared, session: 2, at: p.at(1, 0), user: true})
		}},
		{"only the agent did, at work", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: told, session: 1, at: p.at(1, 0), user: true})
		}},
		{"the user told of it to make room", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: shared, session: 1, at: p.at(5, 0), user: true})
			p.words[4].tidies = true
		}},

		{"the user used that word before there was such a folder", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: shared, session: 1, at: p.at(0, -5), user: true})
		}},
		{"but an agent had made it once before", "hidden", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: command, session: 1, at: p.at(0, -9)}, mention{voice: shared, session: 1, at: p.at(0, -5), user: true})
		}},
		{"or had spoken of it", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: told, session: 1, at: p.at(0, -9)}, mention{voice: shared, session: 1, at: p.at(0, -5), user: true})
		}},
		{"the user said where to put it", "hidden", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: shared, session: 1, at: p.at(0, -5), user: true, exact: true})
		}},
		{"an agent looked how large it is just now", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: told, session: 1, at: p.now - 30*minute})
			w := p.said(1, p.now-31*minute)
			w.tidies, w.looked = true, true
			p.say(w)
		}},
		{"or an hour ago, and said so before", "hidden", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: told, session: 1, at: p.now - 30*minute}, mention{voice: told, session: 1, at: p.at(3, 0)})
		}},
		{"only in a script", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: script, session: 1, at: p.now - 30*minute})
		}},

		// Which film came of them.
		{"the film was there before them", "hidden", func(p *plot) {
			p.turns[0].from = p.at(0, -60)
			p.film.born, p.film.write = p.at(0, -10), p.at(0, -10)
		}},
		{"the film was there before these small pictures", "hidden", func(p *plot) {
			p.turns[0].from = p.at(0, -60)
			p.film.born, p.film.write = p.at(0, -10), p.at(0, -10)
			for i := range 20 {
				p.put(fmt.Sprintf("temp/looks/%02d.png", i), 9e5, p.at(0, 1))
			}
			said := p.takes.said
			p.takes = p.top.down("temp/looks")
			p.takes.said = said
		}},
		{"or came of them", "ticked", func(p *plot) {
			for i := range 20 {
				p.put(fmt.Sprintf("temp/looks/%02d.png", i), 9e5, p.at(0, 1))
			}
			said := p.takes.said
			p.takes = p.top.down("temp/looks")
			p.takes.said = said
		}},
		{"it came a turn later, with a use of them", "ticked", func(p *plot) {
			p.filmed(70)
			p.takes.said = append(p.takes.said, mention{voice: command, session: 1, at: p.at(0, 65)})
		}},
		{"it came a turn later, without one", "hidden", func(p *plot) {
			p.filmed(70)
		}},
		{"it came a turn later, and another one used them", "hidden", func(p *plot) {
			p.filmed(70)
			p.takes.said = append(p.takes.said, mention{voice: command, session: 2, at: p.at(0, 65)})
		}},
		{"nobody told of the film at work", "hidden", func(p *plot) {
			p.film.said = []mention{{voice: shared, session: 1, at: p.at(0, 29), exact: true}}
		}},
		{"it is a sample", "hidden", func(p *plot) { w := p.said(1, p.at(0, 0)); w.waits = true; p.say(w) }},
		{"a sample of another one", "ticked", func(p *plot) { w := p.said(2, p.at(0, 0)); w.waits = true; p.say(w) }},
		{"the film is a trifle", "hidden", func(p *plot) { p.film.bytes = 2e6 }},
		{"it is only a folder of that name", "hidden", func(p *plot) { p.film.dir = true }},
		{"the film is in the folder for passing files", "hidden", func(p *plot) {
			f := p.put("temp/a.mp4", 90e6, p.at(0, 20))
			f.said, p.film.said = p.film.said, nil
		}},
		{"it is called like one", "ticked", func(p *plot) { p.film.name = "temp.mp4" }},

		// More was to come.
		{"one more take", "hidden", func(p *plot) { p.oneMore() }},
		{"one more small picture", "ticked", func(p *plot) { p.put("temp/takes/look.png", 50e3, p.at(0, 25)) }},
		{"a folder that came later", "ticked", func(p *plot) {
			p.put("temp/takes/more/04.mp4", 50e6, p.at(0, 3)).parent.born = p.at(0, 25)
		}},
		{"put off", "hidden", func(p *plot) { w := p.said(1, p.at(1, 60)); w.waits, w.speaks = true, true; p.say(w) }},
		{"something else is put off", "ticked", func(p *plot) { w := p.said(1, p.at(1, 60)); w.waits, w.job = true, true; p.say(w) }},

		// Somebody wants them.
		{"they were handed over", "hidden", func(p *plot) { p.takes.gifts = []span{{from: p.at(0, 0), to: p.at(0, 30), by: 1}} }},
		{"the folder they are in was", "hidden", func(p *plot) { p.takes.parent.gifts = []span{{from: p.at(0, 0), to: p.at(0, 30), by: 1}} }},
		{"something else had that name before", "ticked", func(p *plot) { p.takes.gifts = []span{{from: p.at(-2, 0), to: p.at(-2, 30), by: 1}} }},
		{"by one that had no part in it", "ticked", func(p *plot) { p.takes.gifts = []span{{from: p.at(1, 0), to: p.at(1, 30), by: 2}} }},
		{"by one that was asked for a film", "hidden", func(p *plot) {
			p.takes.gifts = []span{{from: p.at(1, 0), to: p.at(1, 30), by: 2}}
			w := p.said(2, p.at(1, 0))
			w.speaks, w.to = true, p.at(1, 30)
			p.say(w)
		}},
		{"by one while another was asked for a film", "ticked", func(p *plot) {
			p.takes.gifts = []span{{from: p.at(1, 0), to: p.at(1, 30), by: 2}}
			w := p.said(3, p.at(1, 0))
			w.speaks, w.to = true, p.at(1, 30)
			p.say(w)
		}},
		{"by one that was asked for a film the day before", "ticked", func(p *plot) {
			p.takes.gifts = []span{{from: p.at(1, 0), to: p.at(1, 30), by: 2}}
			w := p.said(2, p.at(0, 60))
			w.speaks = true
			p.say(w)
		}},
		{"by one that was asked for a film, with another to come", "hidden", func(p *plot) {
			p.takes.gifts = []span{{from: p.at(1, 0), to: p.at(1, 30), by: 2}}
			w := p.said(2, p.at(1, 0))
			w.speaks, w.waits, w.to = true, true, p.at(1, 30)
			p.say(w)
		}},
		{"by one that was asked for something", "ticked", func(p *plot) {
			p.takes.gifts = []span{{from: p.at(1, 0), to: p.at(1, 30), by: 2}}
			w := p.said(2, p.at(1, 0))
			w.to = p.at(1, 30)
			p.say(w)
		}},
		{"by one that itself spoke of films", "ticked", func(p *plot) {
			p.takes.gifts = []span{{from: p.at(1, 0), to: p.at(1, 30), by: 2}}
			p.say(remark{span: span{from: p.at(1, 0), to: p.at(1, 30), by: 2}, speaks: true})
		}},
		{"handed over to make room", "ticked", func(p *plot) {
			p.takes.gifts = []span{{from: p.at(5, 0), to: p.at(5, 1), by: 1}}
			p.words[4].tidies = true
		}},
		{"handed over to be cut later", "ticked", func(p *plot) {
			p.turns = append([]span{{from: p.at(0, -60), to: p.at(0, 5), by: 1}}, span{from: p.at(0, 8), to: p.at(0, 30), by: 1})
			p.takes.said = append(p.takes.said, mention{voice: command, session: 1, at: p.at(0, 9)})
			p.takes.gifts = []span{{from: p.at(0, 0), to: p.at(0, 5), by: 1}}
			p.say(remark{span: span{from: p.at(0, 4), to: p.at(0, 4), by: 1}, waits: true})
			p.words[len(p.words)-1].to = p.at(0, 5)
		}},
		{"handed over to be cut once something is there", "ticked", func(p *plot) { p.early(remark{later: true}) }},
		{"handed over with a question about the film", "ticked", func(p *plot) { p.early(remark{echo: true, back: true}) }},
		{"with one about its music", "ticked", func(p *plot) { p.early(remark{sounds: true, back: true}) }},
		{"with one about something else", "hidden", func(p *plot) { p.early(remark{back: true}) }},
		{"with a word on the film", "hidden", func(p *plot) { p.early(remark{echo: true, sounds: true}) }},
		{"the user named the folder above before it was there", "ticked", func(p *plot) {
			p.takes.parent.said = append(p.takes.parent.said, mention{voice: shared, session: 1, at: p.at(0, -5), user: true})
		}},
		{"a script takes all of the folder above", "hidden", func(p *plot) { p.takes.parent.aimed = true }},
		{"the user named it by its path", "hidden", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: user, session: 1, at: p.at(1, 0), plain: true})
		}},
		{"or by a word that may be it", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: user, session: 1, at: p.at(1, 0)})
		}},
		{"or to another one", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: user, session: 3, at: p.at(1, 0), plain: true})
		}},
		{"or to make room", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: user, session: 1, at: p.at(5, 0), plain: true})
			p.words[4].tidies = true
		}},
		{"or by that just now", "hidden", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: user, session: 3, at: p.now - 30*minute})
		}},
		{"or just now, to make room", "ticked", func(p *plot) { p.justNow(mention{voice: user, plain: true}) }},
		{"and the agent said it too", "ticked", func(p *plot) { p.justNow(mention{voice: shared, user: true}) }},
		{"the agent said it alone", "hidden", func(p *plot) { p.justNow(mention{voice: shared}) }},
		{"the user told of something in the folder above", "hidden", func(p *plot) {
			p.takes.parent.said = append(p.takes.parent.said, mention{voice: shared, session: 1, at: p.at(1, 0), user: true})
		}},
		{"the agent did", "ticked", func(p *plot) {
			p.takes.parent.said = append(p.takes.parent.said, mention{voice: shared, session: 1, at: p.at(1, 0)})
		}},
		{"an agent named it at work, by its path", "ticked", func(p *plot) {
			p.takes.said = append(p.takes.said, mention{voice: told, session: 1, at: p.at(1, 0), plain: true, user: true})
		}},
		{"what happens only once", "hidden", func(p *plot) { w := p.said(1, p.at(0, 0)); w.live = true; p.say(w) }},
		{"what is called like that, and took long", "hidden", func(p *plot) { p.event(10*minute, 1) }},
		{"and did not", "ticked", func(p *plot) { p.event(10*minute-1, 1) }},
		{"and another one was at work", "ticked", func(p *plot) { p.event(10*minute, 2) }},
		{"later, and not of films", "ticked", func(p *plot) { w := p.said(1, p.at(1, 60)); w.live, w.pleased = true, true; p.say(w) }},
		{"later, and of films", "hidden", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.live, w.speaks, w.pleased = true, true, true
			p.say(w)
		}},
		{"to another one", "ticked", func(p *plot) { w := p.said(2, p.at(0, 0)); w.live = true; p.say(w) }},
		{"the user keeps all of them", "hidden", func(p *plot) { w := p.said(2, p.at(3, 0)); w.spares = true; p.say(w) }},
		{"to be kept", "hidden", func(p *plot) { w := p.said(1, p.at(1, 60)); w.keeps, w.speaks = true, true; p.say(w) }},

		// Somebody used them.
		{"used on the third day", "listed", func(p *plot) { p.takes.uses = []use{{at: p.at(3, 0), by: 1}} }},
		{"used on the second day", "ticked", func(p *plot) { p.takes.uses = []use{{at: p.at(2, 0), by: 1}} }},
		{"for sure, on the third day", "hidden", func(p *plot) { p.uses(p.at(3, 0), 1) }},
		{"for sure, and a film came of that", "listed", func(p *plot) {
			p.uses(p.at(3, 0), 1)
			p.film.write = p.at(3, 5)
		}},
		{"in the turn the film was made in", "listed", func(p *plot) { p.now = p.at(2, 60); p.uses(p.at(0, 28), 1) }},
		{"while making room", "ticked", func(p *plot) { p.uses(p.at(5, 0), 1); p.words[4].tidies = true }},
		{"while making room, for a film", "hidden", func(p *plot) {
			p.makingRoom(span{from: p.at(5, 0), by: 1, works: [workCount]bool{render: true}})
		}},
		{"days after room was made", "hidden", func(p *plot) { p.uses(p.at(5, 0), 1); p.words[0].tidies = true }},
		{"while making room, to copy them", "hidden", func(p *plot) { p.makingRoom(span{from: p.at(5, 0), by: 1, works: [workCount]bool{copying: true}}) }},
		{"while making room, with some command", "ticked", func(p *plot) { p.makingRoom(span{from: p.at(5, 0), by: 1}) }},
		{"while making room, and a film came later", "ticked", func(p *plot) {
			p.makingRoom(span{from: p.at(5, 0) + 5, by: 1, works: [workCount]bool{render: true}})
		}},
		{"while making room, and another one made a film", "ticked", func(p *plot) {
			p.makingRoom(span{from: p.at(5, 0), by: 2, works: [workCount]bool{render: true}})
		}},
		{"the folder above was used, all of it", "hidden", func(p *plot) {
			p.takes.parent.uses = []use{{at: p.at(3, 0), by: 1, sure: true, all: true}}
		}},
		{"or something in there", "ticked", func(p *plot) { p.takes.parent.uses = []use{{at: p.at(3, 0), by: 1, sure: true}} }},

		// A script that goes through them ran, or was changed.
		{"written on the fourth day", "listed", func(p *plot) { p.script(mention{voice: wrote, session: 1, at: p.at(4, 0)}) }},
		{"written before the film", "ticked", func(p *plot) { p.script(mention{voice: wrote, session: 1, at: p.at(0, 2)}) }},
		{"written twice, the later one first", "listed", func(p *plot) {
			p.script(mention{voice: wrote, session: 1, at: p.at(4, 0)}).said = append(p.top.kids["make.py"].said, mention{voice: wrote, session: 1, at: p.at(1, 0)})
		}},
		{"spoken of", "ticked", func(p *plot) { p.script(mention{voice: told, session: 1, at: p.at(4, 0)}) }},
		{"spoken of, while something ran", "ticked", func(p *plot) {
			p.script(mention{voice: told, session: 1, at: p.at(4, 0)})
			p.runs = []span{{from: p.at(4, 0), by: 1}}
		}},
		{"written from another project", "ticked", func(p *plot) { p.script(mention{voice: wrote, session: 7, at: p.at(4, 0)}) }},
		{"written to make room", "ticked", func(p *plot) {
			p.script(mention{voice: wrote, session: 1, at: p.at(4, 0)})
			p.words[3].tidies = true
		}},
		{"run", "listed", func(p *plot) {
			p.script(mention{voice: command, session: 1, at: p.at(4, 0)})
			p.runs = []span{{from: p.at(4, 0), by: 1}}
		}},
		{"looked at", "ticked", func(p *plot) {
			p.script(mention{voice: command, session: 1, at: p.at(4, 0)})
			p.runs = []span{{from: p.at(4, 0), by: 1, idle: true}}
		}},
		{"while another one ran something", "ticked", func(p *plot) {
			p.script(mention{voice: command, session: 1, at: p.at(4, 0)})
			p.runs = []span{{from: p.at(4, 0), by: 2}, {from: p.at(3, 0), by: 1}}
		}},
		{"by one that is run by another", "listed", func(p *plot) {
			k := p.script(mention{voice: told, session: 1, at: p.at(4, 0)})
			all := p.put("all.cmd", 100, p.began)
			all.said = []mention{{voice: wrote, session: 1, at: p.at(4, 0)}}
			p.ties = append(p.ties, tie{all, k})
		}},
		{"by one that goes through the folder above", "listed", func(p *plot) {
			k := p.put("all.py", 100, p.began)
			k.said = []mention{{voice: wrote, session: 1, at: p.at(4, 0)}}
			p.roams = []tie{{k, p.takes.parent}}
		}},
		{"by one that goes through the project", "ticked", func(p *plot) {
			k := p.put("all.py", 100, p.began)
			k.said = []mention{{voice: wrote, session: 1, at: p.at(4, 0)}}
			p.roams = []tie{{k, p.top}}
		}},
		{"by one that goes through another folder", "ticked", func(p *plot) {
			k := p.put("all.py", 100, p.began)
			k.said = []mention{{voice: wrote, session: 1, at: p.at(4, 0)}}
			p.roams = []tie{{k, p.film.parent}}
			p.ties = []tie{{k, p.film}}
		}},

		// Who told of the film.
		{"only the user did", "hidden", func(p *plot) { p.film.said[1].user = true }},
		{"only the user did, a week ago", "undone", func(p *plot) { p.film.said[1].user = true; p.now = p.at(9, 0) }},
		{"the agent told where it is", "ticked", func(p *plot) {
			p.film.said[1].user = true
			p.film.parent.said = append(p.film.parent.said, mention{voice: shared, session: 1, at: p.at(0, 29), exact: true})
		}},
		{"the agent told of a folder of that name", "hidden", func(p *plot) {
			p.film.said[1].user = true
			p.film.parent.said = append(p.film.parent.said, mention{voice: shared, session: 1, at: p.at(0, 29)})
		}},

		// What was said of the film.
		{"more of it, on the third day", "hidden", func(p *plot) { w := p.said(1, p.at(3, 60)); w.speaks = true; p.say(w) }},
		{"more of it, on the first", "listed", func(p *plot) { w := p.said(1, p.at(1, 60)); w.speaks = true; p.say(w) }},
		{"more of it, and the agent told them something", "listed", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.speaks, w.took = true, &remark{asks: true, unread: true, learns: true}
			p.say(w)
		}},
		{"more of it, and it tried", "listed", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.sounds, w.took = true, &remark{asks: true, unread: true, learns: true}
			p.say(w)
			p.runs = []span{{from: w.from, by: 1}}
			p.film.said = append(p.film.said, mention{voice: command, session: 1, at: w.from})
		}},
		{"the film is to be another way, and it tried", "listed", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.speaks, w.took = true, &remark{asks: true, unread: true, learns: true}
			p.say(w)
			p.runs = []span{{from: w.from, by: 1}}
			p.film.said = append(p.film.said, mention{voice: command, session: 1, at: w.from})
		}},
		{"two films are, and only the other one was made anew", "listed", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.text, w.took = "两条都停久点", &remark{asks: true, unread: true, learns: true}
			p.say(w)
			p.runs = []span{{from: w.from, by: 1}}
			f := p.put("成片/b.mp4", 90e6, p.at(0, -60))
			f.write, f.said = w.from, []mention{{voice: shared, session: 1, at: w.from, exact: true}}
		}},
		{"that one was too fast, to another one", "listed", func(p *plot) {
			w := p.said(2, p.at(1, 60))
			w.text, w.took = "上次那个有点闷", &remark{asks: true, unread: true, learns: true}
			p.homes[2] = "c:/p/"
			p.say(w)
		}},
		{"something, and it had a look at the film", "ticked", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.took = &remark{asks: true, unread: true, learns: true}
			p.say(w)
			p.runs = []span{{from: w.from, by: 1}}
			p.film.said = append(p.film.said, mention{voice: command, session: 1, at: w.from})
		}},
		{"more of it, once they say so, and it did other work", "listed", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.speaks, w.back, w.took = true, true, &remark{asks: true, unread: true}
			p.say(w)
			p.runs = []span{{from: w.from, by: 1}}
		}},
		{"one of the things they asked for is not done", "listed", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.took = &remark{asks: true, unread: true, undone: true}
			p.say(w)
			p.runs = []span{{from: w.from, by: 1}}
		}},
		{"a question about one of several", "ticked", func(p *plot) {
			w := p.said(2, p.at(1, 60))
			w.text, w.learns = "第一条讲了什么", true
			p.homes[2] = "c:/p/"
			p.say(w)
		}},
		{"a question about it, on the first", "ticked", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.speaks, w.learns = true, true
			p.say(w)
		}},
		{"a question that wants a change", "listed", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.speaks, w.learns, w.alters = true, true, true
			p.say(w)
		}},
		{"a question the agent had one about", "listed", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.speaks, w.learns, w.back = true, true, true
			p.say(w)
		}},
		{"they were only looked at, on the first", "ticked", func(p *plot) {
			w := p.said(1, p.at(1, 60))
			w.speaks = true
			p.say(w)
			p.uses(w.from, 1)
			p.runs = []span{{from: w.from, by: 1}}
		}},
		{"what is asked for tomorrow", "undone", func(p *plot) { p.tomorrow(remark{speaks: true}, 1) }},
		{"other work is, tomorrow", "listed", func(p *plot) { p.tomorrow(remark{}, 1) }},
		{"the music is, tomorrow", "undone", func(p *plot) { p.tomorrow(remark{sounds: true}, 1) }},
		{"the film is, says the answer", "undone", func(p *plot) { p.tomorrow(remark{echo: true}, 1) }},
		{"another version is, tomorrow", "undone", func(p *plot) { p.tomorrow(remark{text: "明天再出一版"}, 1) }},
		{"that is, says another one", "undone", func(p *plot) { p.tomorrow(remark{text: "上次那个明天弄"}, 2) }},
		{"another film is, but the answer does not say so", "undone", func(p *plot) {
			p.put("temp/报名/1.mp4", 50e6, p.at(0, 1))
			p.film.name = "签到演示.mp4"
			p.tomorrow(remark{text: "报名那条明天再剪", took: &remark{asks: true, unread: true, echo: true, later: true}}, 2)
		}},
		{"nobody can tell, just now", "hidden", func(p *plot) { p.say(p.said(1, p.now-30*minute)) }},
		{"nobody can tell, just now, and of another day either", "hidden", func(p *plot) { p.say(p.said(1, p.now-30*minute)); p.say(p.said(1, p.at(2, 0))) }},
		{"nobody can tell, two hours ago", "listed", func(p *plot) { p.say(p.said(1, p.now-120*minute)) }},
		{"a hint, just now", "listed", func(p *plot) {
			w := p.said(1, p.now-30*minute)
			w.sounds, w.looked = true, true
			p.say(w)
			p.runs = []span{{from: w.from, by: 1}}
		}},

		// The takes themselves were spoken of. The film is a week old by now.
		{"nobody touches them, says the agent", "spoken", func(p *plot) { p.of(1, remark{kept: true, learns: true, text: "几段"}, false) }},
		{"it says so after other work", "spoken", func(p *plot) { p.of(1, remark{kept: true}, true) }},
		{"another one says so", "spoken", func(p *plot) { p.of(2, remark{kept: true, learns: true, text: "几段"}, true) }},
		{"it says so of some files", "spoken", func(p *plot) {
			p.of(1, remark{kept: true, learns: true, took: &remark{asks: true, unread: true, learns: true}}, false)
		}},
		{"another one says so of some files", "ticked", func(p *plot) {
			p.of(2, remark{kept: true, learns: true, took: &remark{asks: true, unread: true, learns: true}}, false)
		}},
		{"it leaves something alone", "spoken", func(p *plot) {
			p.of(1, remark{learns: true, took: &remark{asks: true, unread: true, learns: true, vows: true}}, false)
		}},
		{"it leaves something alone, and did other work", "ticked", func(p *plot) {
			p.of(1, remark{learns: true, took: &remark{asks: true, unread: true, learns: true, vows: true}}, true)
		}},
		{"it nodded at something", "unclear", func(p *plot) { p.of(2, remark{nodded: true}, false) }},
		{"it nodded, and did it", "ticked", func(p *plot) {
			p.of(2, remark{nodded: true, took: &remark{asks: true, unread: true, learns: true}}, false)
			p.edits = append(p.edits, span{from: p.at(2, 0), by: 2})
		}},
		{"it nodded, in another project", "ticked", func(p *plot) { p.of(7, remark{nodded: true}, false) }},
		{"it nodded before the film was there", "ticked", func(p *plot) {
			w := p.said(1, p.at(0, 5))
			w.nodded = true
			p.say(w)
		}},
		{"it nodded, about another film", "ticked", func(p *plot) {
			p.put("temp/报名/1.mp4", 50e6, p.at(0, 1))
			p.film.name = "签到演示.mp4"
			p.of(2, remark{nodded: true, text: "报名那条先这么着"}, false)
		}},
		{"nobody can read what it said", "unclear", func(p *plot) {
			p.of(2, remark{learns: true, took: &remark{asks: true, unread: true, learns: true, strange: true}}, true)
		}},
		{"and in another project", "ticked", func(p *plot) {
			p.of(7, remark{learns: true, took: &remark{asks: true, unread: true, learns: true, strange: true}}, true)
		}},
		{"another one, when it was asked", "spoken", func(p *plot) { p.of(2, remark{kept: true, text: "素材几段"}, true) }},
		{"what was recorded is to be kept", "spoken", func(p *plot) { p.of(2, remark{keeps: true, text: "昨天录好的几段留着"}, true) }},
		{"something is to be kept", "ticked", func(p *plot) { p.of(2, remark{keeps: true, text: "昨天那几份合同留着"}, true) }},
		{"another one, when it was told to keep something", "spoken", func(p *plot) { p.of(2, remark{kept: true, keeps: true}, true) }},
		{"another one, about those from before", "spoken", func(p *plot) { p.of(2, remark{kept: true, text: "上次几段"}, true) }},
		{"one in another project", "ticked", func(p *plot) { p.of(7, remark{kept: true, text: "素材几段"}, true) }},
		{"the user speaks of them", "spoken", func(p *plot) { p.of(1, remark{raw: true, replied: true, learns: true}, false) }},
		{"and nobody answers", "ticked", func(p *plot) { p.of(1, remark{raw: true, learns: true}, false) }},
		{"and it does other work", "ticked", func(p *plot) { p.of(1, remark{raw: true, replied: true}, true) }},
		{"and to another one", "ticked", func(p *plot) { p.of(2, remark{raw: true, replied: true, learns: true}, false) }},
		{"of those from before", "spoken", func(p *plot) { p.of(2, remark{raw: true, past: true}, true) }},
		{"of those of another film", "ticked", func(p *plot) {
			p.put("temp/报名/1.mp4", 50e6, p.at(0, 1))
			p.film.name = "签到演示.mp4"
			p.of(2, remark{raw: true, past: true, text: "报名的录屏"}, true)
		}},
		{"only praise", "ticked", func(p *plot) { p.of(1, remark{raw: true, past: true, pleased: true}, true) }},
		{"a new job", "ticked", func(p *plot) { p.of(1, remark{raw: true, past: true, job: true}, true) }},
		{"to make room", "ticked", func(p *plot) { p.of(1, remark{kept: true, tidies: true, text: "清理空间"}, true) }},
		{"to make room, but not there", "spoken", func(p *plot) { p.of(1, remark{kept: true, tidies: true, text: "清理空间，录屏别动"}, true) }},
		{"to make room, and nothing was said of them", "ticked", func(p *plot) { p.of(1, remark{raw: true, past: true, tidies: true, text: "清理录屏"}, true) }},
		{"another film came of it", "ticked", func(p *plot) {
			p.of(1, remark{raw: true, past: true, text: "上次的"}, true)
			f := p.put("成片/b.mp4", 90e6, p.at(2, 0))
			f.said = []mention{{voice: shared, session: 1, at: p.at(2, 0), exact: true}}
		}},
		{"an agent said it to itself", "ticked", func(p *plot) {
			p.of(1, remark{raw: true, past: true}, true)
			p.words[len(p.words)-1].asks = false
		}},
		{"before the film was made", "ticked", func(p *plot) {
			p.of(1, remark{raw: true, past: true}, true)
			p.words[len(p.words)-1].span = span{from: p.at(0, 2), to: p.at(0, 3), by: 1}
		}},

		// They took long to record.
		{"half an hour for three", "long", func(p *plot) { p.runs = []span{{from: p.at(0, 0), to: p.at(0, 30), by: 1}} }},
		{"less than that", "ticked", func(p *plot) { p.runs = []span{{from: p.at(0, 0), to: p.at(0, 30) - 1, by: 1}} }},
		{"by one that had no part in it", "ticked", func(p *plot) { p.runs = []span{{from: p.at(0, 0), to: p.at(0, 30), by: 2}} }},
		{"a long command that made none", "ticked", func(p *plot) { p.runs = []span{{from: p.at(1, 0), to: p.at(1, 30), by: 1}} }},
		{"one before them that made none", "ticked", func(p *plot) { p.runs = []span{{from: p.at(-1, 0), to: p.at(-1, 30), by: 1}} }},
		{"with some small pictures", "long", func(p *plot) {
			p.runs = []span{{from: p.at(0, 0), to: p.at(0, 30), by: 1}}
			p.put("temp/takes/look.png", 50e3, p.at(0, 3))
		}},

		// Days that count.
		{"two days with the same agent", "listed", func(p *plot) { p.words = p.words[:2] }},
		{"and two in another conversation there", "ticked", func(p *plot) { p.other("c:/p/") }},
		{"opened in the folder above", "ticked", func(p *plot) { p.other("c:/p/temp/") }},
		{"opened further down", "ticked", func(p *plot) { p.other("c:/p/temp/takes/x/") }},
		{"opened next to it", "listed", func(p *plot) { p.other("c:/p/web/") }},
		{"opened in another project", "listed", func(p *plot) { p.other("c:/q/") }},
		{"opened above the project", "listed", func(p *plot) { p.other("c:/") }},
		{"still to come", "listed", func(p *plot) { p.other("c:/p/"); p.now = p.at(2, 60) }},
		{"nobody was there", "listed", func(p *plot) {
			p.words[3].there, p.words[4].there, p.words[2].there = false, false, false
		}},
		{"a maker opened elsewhere", "ticked", func(p *plot) { p.homes[1] = "" }},

		// Or a week by the calendar, however little the user did, or however much.
		{"a week", "ticked", func(p *plot) { p.weekAfter(p.at(0, 20)) }},
		{"not quite a week", "listed", func(p *plot) { p.weekAfter(p.at(0, 19)) }},
		{"a week, and the user still talks to that agent", "ticked", func(p *plot) {
			p.weekAfter(p.at(0, 20))
			p.words[1].from, p.words[1].to = p.at(6, 0), p.at(6, 1)
		}},
		{"a week, and about the film", "hidden", func(p *plot) {
			p.weekAfter(p.at(0, 20))
			w := p.said(1, p.at(4, 0))
			w.speaks = true
			p.say(w)
		}},
		{"a week after that", "ticked", func(p *plot) {
			w := p.said(1, p.at(4, 0))
			w.speaks = true
			p.say(w)
			p.weekAfter(p.at(4, 1))
		}},
		{"a week after they may have been used", "ticked", func(p *plot) {
			p.takes.uses = []use{{at: p.at(3, 0), by: 1}}
			p.weekAfter(p.at(3, 0))
		}},
		{"another take, and a week", "undone", func(p *plot) { p.oneMore(); p.weekAfter(p.at(0, 25)) }},
		{"another take, and not quite a week", "hidden", func(p *plot) { p.oneMore(); p.weekAfter(p.at(0, 24)) }},
		{"another take, a week, and other work", "undone", func(p *plot) {
			p.oneMore()
			p.weekAfter(p.at(0, 25))
			p.words[1].from, p.words[1].to = p.at(6, 0), p.at(6, 1)
		}},
		{"another take, and it was used meanwhile", "hidden", func(p *plot) {
			p.oneMore()
			p.uses(p.at(3, 0), 1)
			p.weekAfter(p.at(0, 25))
		}},
		{"another take, and it may have been", "hidden", func(p *plot) {
			p.oneMore()
			p.takes.uses = []use{{at: p.at(3, 0), by: 1}}
			p.weekAfter(p.at(0, 25))
		}},
	} {
		p := newPlot()
		if c.do(p); p.result() != c.want {
			t.Errorf("%s: %s, want %s", c.name, p.result(), c.want)
		}
	}
}

// event has the takes recorded of a page that is called like one. The agent looks
// around for some time, and records none of them while it does.
func (p *plot) event(took int64, by int) {
	w := p.said(1, p.at(0, -20))
	w.event = true
	p.say(w)
	p.runs = []span{{from: w.from, to: w.from + took, by: by}, {from: p.at(1, 0), to: p.at(1, 30), by: 1}}
}

// of has something said of the takes on the second day. The film is a week old by
// now, so that nothing but that keeps them.
func (p *plot) of(by int, w remark, busy bool) {
	p.homes[2], p.homes[7] = "c:/p/", "c:/q/"
	w.span, w.asks = span{from: p.at(2, 0), to: p.at(2, 1), by: by}, true
	p.say(w)
	if busy {
		p.runs = append(p.runs, span{from: w.from, by: by})
	}
	p.now = p.at(20, 0)
}

// justNow has the user speak of the takes to make room, and an agent that has
// other things to tell.
func (p *plot) justNow(m mention) {
	w := p.said(1, p.now-30*minute)
	w.tidies, w.took = true, &remark{asks: true, unread: true, learns: true}
	p.say(w)
	m.session, m.at = 1, w.from
	p.takes.said = append(p.takes.said, m)
}

// early has the agent hand over the takes before it cuts them.
func (p *plot) early(w remark) {
	p.turns = append([]span{{from: p.at(0, -60), to: p.at(0, 5), by: 1}}, span{from: p.at(0, 8), to: p.at(0, 30), by: 1})
	p.takes.said = append(p.takes.said, mention{voice: command, session: 1, at: p.at(0, 9)})
	p.takes.gifts = []span{{from: p.at(0, 0), to: p.at(0, 5), by: 1}}
	w.span = span{from: p.at(0, 4), to: p.at(0, 5), by: 1}
	p.say(w)
}

// tomorrow puts something off on the first day, and nobody comes back to it.
func (p *plot) tomorrow(w remark, by int) {
	p.homes[2] = "c:/p/"
	w.span, w.asks, w.later = span{from: p.at(1, 60), to: p.at(1, 61), by: by}, true, true
	p.say(w)
	p.now = p.at(1, 60) + untouched + 60*minute
	if by == 1 && w == (remark{span: w.span, asks: true, later: true}) {
		p.now -= day // it was some wish, for all anybody can tell
	}
}

// makingRoom has the user ask for room on the last day, when a command used the
// takes. ran is what else is known of that time.
func (p *plot) makingRoom(ran span) {
	p.uses(p.at(5, 0), 1)
	p.words[4].tidies = true
	p.runs = []span{ran}
}

// weekAfter leaves two of the days of work, and looks a week after something.
func (p *plot) weekAfter(at int64) {
	p.words = append(p.words[:2:2], p.words[5:]...)
	p.now = at + untouched
}

// oneMore is a take from after the film.
func (p *plot) oneMore() { p.put("temp/takes/04.mp4", 50e6, p.at(0, 25)) }

// other leaves two of the days of work, and gives two more to a conversation that
// was opened in a folder.
func (p *plot) other(home string) {
	p.words = p.words[:2]
	p.homes[2] = home
	for d := range int64(2) {
		w := p.said(2, p.at(4+d, 0))
		w.asks = false
		p.say(w)
	}
}

func TestWhatAMessageHasToDoWithAFilm(t *testing.T) {
	testenv.Home(t)
	const ran, edited, looksAtFilm, usesTakes, looksAtScript, madeAnew, elsewhereToo, otherFilm, otherAnew, usesFilm, otherTakes, tellsOfFilm = 1, 2, 4, 8, 16, 32, 64, 128, 256, 512, 1024, 2048
	const there = 4 // another conversation, opened in the project
	for _, c := range []struct {
		name string
		by   int
		w    remark
		then int // what the agent did
		want bearing
	}{
		{"cut it anew", 1, remark{speaks: true}, 0, wished},
		{"the same, and it did", 1, remark{speaks: true}, madeAnew, hinted},
		{"the same, and it only answered", 1, remark{speaks: true, learns: true}, 0, wished},
		{"praise", 1, remark{speaks: true, pleased: true}, 0, apart},
		{"to make room", 1, remark{speaks: true, tidies: true}, 0, apart},
		{"a new job", 1, remark{speaks: true, job: true}, 0, hinted},
		{"a new job without films", 1, remark{job: true}, 0, apart},
		{"nobody knows what they said, and nothing was done", 1, remark{unread: true}, 0, doubted},
		{"it only looked around", 1, remark{looked: true}, 0, apart},
		{"it only looked around, for a change", 1, remark{looked: true, alters: true}, 0, doubted},
		{"it only looked around, and asked", 1, remark{looked: true, back: true}, 0, doubted},
		{"a question that has its answer", 1, remark{learns: true}, 0, apart},
		{"other work", 1, remark{alters: true}, ran, apart},
		{"other work, by hand", 1, remark{alters: true}, edited, apart},
		{"other work, of another one", 1, remark{alters: true}, ran | elsewhereToo, doubted},
		{"other work, and the music", 1, remark{sounds: true}, ran, hinted},
		{"other work, with the film", 1, remark{}, ran | looksAtFilm, wished},

		// Nobody knows what they said, and only the agent tells.
		{"and it told them something", 1, remark{unread: true, learns: true}, 0, apart},
		{"and it looked for something", 1, remark{unread: true, looked: true}, 0, apart},
		{"and it did other work", 1, remark{unread: true}, ran, apart},
		{"and it answers about the film", 1, remark{unread: true, learns: true, echo: true}, 0, doubted},
		{"and it does so after other work", 1, remark{unread: true, replied: true, echo: true}, ran, hinted},
		{"and it has a question", 1, remark{unread: true, learns: true, back: true}, 0, doubted},
		{"and one thing is not done", 1, remark{unread: true, undone: true}, ran, doubted},
		{"and another one did not do one thing", there, remark{unread: true, undone: true}, ran, doubted},
		{"and they thank it", 1, remark{unread: true, pleased: true}, 0, apart},
		{"and it went through all there is", 1, remark{tidies: true, alters: true}, 0, apart},
		{"wishes nobody may tell from others", 1, remark{waits: true}, 0, doubted},
		{"what is to be kept", 1, remark{keeps: true}, 0, doubted},
		{"the music, and it answers", 1, remark{sounds: true, learns: true}, 0, hinted},
		{"another version, later", 1, remark{later: true, text: "明天再出一版"}, 0, doubted},
		{"another version, and nobody says when", 1, remark{text: "出一版"}, 0, apart},
		{"something, later", 1, remark{later: true, text: "明天再说"}, 0, apart},
		{"to another one, which used the film", there, remark{}, ran | usesFilm, hinted},
		{"to one that did not use it, while another did", there, remark{}, ran | usesFilm | elsewhereToo, apart},
		{"with the film, of another one", 1, remark{unread: true}, ran | looksAtFilm | elsewhereToo, doubted},
		{"other work, with the takes", 1, remark{}, ran | usesTakes, wished},
		{"with the takes, of another one", 1, remark{unread: true}, ran | usesTakes | elsewhereToo, doubted},
		{"a question that names it, and has its answer", 1, remark{text: "春游记怎么样", learns: true}, 0, apart},
		{"other work, on the script", 1, remark{}, ran | looksAtScript, doubted},
		{"on the script, of another one", 1, remark{looked: true}, looksAtScript | elsewhereToo, apart},
		{"in so many words", 1, remark{filmed: true}, ran, doubted},
		{"elsewhere, about something from before", 2, remark{filmed: true, speaks: true, text: "把上次的视频改一下"}, 0, wished},
		{"elsewhere, about some film", 2, remark{filmed: true, speaks: true, text: "做个视频"}, 0, hinted},
		{"elsewhere, about some film, and made it", 2, remark{filmed: true, speaks: true, text: "做个视频"}, ran, apart},
		{"elsewhere, by its name", 2, remark{speaks: true, text: "剪一下春游记"}, 0, wished},
		{"elsewhere, by its name alone", 2, remark{text: "春游记怎么样"}, 0, hinted},
		{"elsewhere, something else", 2, remark{text: "天气怎么样"}, 0, apart},

		// What the agent said tells what it was about.
		{"a question, and the answer is about the film", 1, remark{learns: true, echo: true}, 0, doubted},
		{"other work, and a question about the film", 1, remark{learns: true, echo: true, back: true}, ran, doubted},
		{"other work, and a question about the music", 1, remark{sounds: true, back: true}, ran, doubted},
		{"other work, and a question about the cut", 1, remark{speaks: true, back: true}, ran, wished},
		{"an answer to what it had asked", 1, remark{tells: true, alters: true}, 0, apart},
		{"the same, and it worked with the film", 1, remark{tells: true}, ran | looksAtFilm, wished},
		{"the same, and that was about cuts", 1, remark{tells: true, speaks: true}, 0, wished},
		{"the same, and about the music", 1, remark{tells: true, sounds: true}, 0, doubted},
		{"the same, and the answer is about the film", 1, remark{tells: true, echo: true}, 0, doubted},
		{"the same, and something is to be kept", 1, remark{tells: true, keeps: true}, 0, doubted},
		{"other work, and a question about that", 1, remark{back: true}, ran, apart},
		{"other work, going by the answer", 1, remark{sounds: true, replied: true}, ran, apart},
		{"and by the answer that has cuts", 1, remark{speaks: true, replied: true}, ran, apart},
		{"other work, but the answer is about the film", 1, remark{sounds: true, replied: true, echo: true}, ran, hinted},
		{"about that name, says the answer", 1, remark{echo: true, text: "那个名字遮住了吧"}, ran, hinted},
		{"about a name, says the answer", 1, remark{echo: true, text: "名字遮住了吧"}, ran, apart},
		{"it had somebody else do other work", 1, remark{alters: true, did: true}, 0, apart},
		{"to another one, and the answer is about the film", there, remark{echo: true}, 0, doubted},
		{"the same in another project", 2, remark{echo: true}, 0, apart},
		{"the same, and it did other work", there, remark{echo: true}, ran, apart},
		{"and had a question about the film", there, remark{echo: true, back: true}, ran, doubted},
		{"to another one, about that", there, remark{text: "上次那个太快了"}, 0, doubted},
		{"and it did other work", there, remark{text: "上次那个太快了"}, ran, apart},
		{"to another one, about some film, and it asked", there, remark{filmed: true, back: true}, 0, doubted},
		{"about some music, and it asked", there, remark{sounds: true, back: true}, 0, doubted},
		{"about anything, and it asked", there, remark{back: true}, 0, apart},
		{"to another one, about some film, and it looked at this one", there, remark{filmed: true}, ran | looksAtFilm, hinted},

		{"the music, and it only looked", 1, remark{sounds: true, looked: true, replied: true}, 0, hinted},
		{"about that, and it looked for something else", there, remark{text: "上次导出的表在哪", looked: true, replied: true}, 0, apart},
		{"about the first one", there, remark{text: "第一条讲得太赶", looked: true, replied: true}, 0, doubted},
		{"and said nothing", there, remark{text: "上次导出的表在哪", looked: true}, 0, doubted},
		{"and did not look", there, remark{text: "上次导出的表在哪", replied: true}, 0, doubted},
		{"and spoke of the film", there, remark{text: "上次导出的表在哪", looked: true, replied: true, echo: true}, 0, doubted},
		{"its ending, by its name, and it is not done yet", there, remark{sounds: true, back: true, text: "春游记结尾太急"}, ran, doubted},
		{"and it is done", there, remark{sounds: true, text: "春游记结尾太急"}, ran, apart},
		{"by its name, and it is not done yet", there, remark{back: true, text: "春游记太急"}, ran, apart},
		{"some ending, and it is not done yet", there, remark{sounds: true, back: true, text: "结尾太急"}, ran, apart},

		// Another film came of it.
		{"another version, as a film of its own", 1, remark{speaks: true, filmed: true, text: "再出一条短的"}, ran | otherFilm, wished},
		{"a film for the teachers", 1, remark{speaks: true, filmed: true, text: "给老师录一条"}, ran | otherFilm, apart},
		{"and one of the same takes", 1, remark{speaks: true, filmed: true, text: "给老师录一条"}, ran | otherFilm | usesTakes, wished},
		{"one that was there is made anew instead", 1, remark{speaks: true, filmed: true, text: "结尾太突然"}, ran | otherAnew, wished},
		{"both are to be, and only the other one was", there, remark{text: "两条都停久点"}, ran | otherAnew, wished},
		{"this one is to be, and only the other one was", there, remark{text: "春游记停久点"}, ran | otherAnew, wished},
		{"it does not say which, and the other one was", there, remark{text: "停久点"}, ran | otherAnew, apart},
		{"both are to be, and a new one came", there, remark{text: "照着两条再来"}, ran | otherFilm, apart},
		{"I cannot follow it myself, and the other one was", there, remark{text: "我自己都跟不上"}, ran | otherAnew, apart},
		{"both are to be, and I cannot follow", there, remark{text: "我自己都跟不上，两条都是"}, ran | otherAnew, wished},
		{"others were recorded, and it asked about them", there, remark{echo: true, back: true, sounds: true}, ran | otherTakes, apart},
		{"the same, and that was about this one", there, remark{echo: true, back: true, sounds: true, text: "上次那个再录一遍"}, ran | otherTakes, doubted},
		{"to make room, and it named the film", 1, remark{speaks: true, tidies: true}, tellsOfFilm, hinted},
		{"about that, by its name, and it looked for something", there, remark{text: "上次春游记里有没有讲过", looked: true, replied: true}, 0, doubted},
		{"both are to be, and it used these", 1, remark{text: "两条都停久点"}, ran | otherAnew | usesTakes, wished},
	} {
		p := newPlot()
		p.film.name = "春游记.mp4"
		p.homes[there] = "c:/p/"
		if c.then&(otherFilm|otherAnew) != 0 {
			f := p.put("成片/b.mp4", 90e6, p.at(2, 5))
			f.said = []mention{{voice: shared, session: 1, at: p.at(2, 9), exact: true}}
			if c.then&otherAnew != 0 {
				f.born = p.at(0, -60)
			}
		}
		if c.then&otherTakes != 0 {
			p.put("temp/报名/1.mp4", 50e6, p.at(2, 5))
		}
		if c.then&tellsOfFilm != 0 {
			p.film.said = append(p.film.said, mention{voice: final, session: 1, at: p.at(2, 9), exact: true})
		}
		k := p.script(mention{voice: wrote, session: 1, at: p.at(0, 2)})
		cut := p.cut(p.takes, p.films())
		w := c.w
		w.span, w.asks = span{from: p.at(2, 0), to: p.at(2, 10), by: c.by}, true
		by, at := c.by, p.at(2, 5)
		if c.then&elsewhereToo != 0 {
			by = 3
		}
		if c.then&ran != 0 {
			p.runs = append(p.runs, span{from: at, by: by}, span{from: at, by: c.by, idle: true}, span{from: p.at(3, 0), by: c.by})
		}
		if c.then&edited != 0 {
			p.edits = append(p.edits, span{from: at, by: by})
		}
		if c.then&looksAtFilm != 0 {
			p.film.said = append(p.film.said, mention{voice: told, session: by, at: at}, mention{voice: user, session: c.by, at: at}, mention{voice: told, session: c.by, at: p.at(3, 0)},
				mention{voice: stay, session: c.by, at: at}, mention{voice: shared, session: c.by, at: at, user: true})
		}
		if c.then&usesFilm != 0 {
			p.film.uses = append(p.film.uses, use{at: at, by: by}, use{at: at, by: 9}, use{at: p.at(3, 0), by: c.by})
		}
		if c.then&usesTakes != 0 {
			cut.worked = append(cut.worked, span{from: at, by: by}, span{from: at, by: 3}, span{from: p.at(3, 0), by: c.by})
		}
		if c.then&looksAtScript != 0 {
			k.said = append(k.said, mention{voice: told, session: by, at: at}, mention{voice: user, session: c.by, at: at}, mention{voice: told, session: c.by, at: p.at(3, 0)})
		}
		if c.then&madeAnew != 0 {
			p.film.write = at
		}
		if got := p.bears(cut, w); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
		// Before the film was there, it was about how to make it.
		if w.from = p.at(0, 30); p.bears(cut, w) != apart {
			t.Errorf("%s, before the film: %d", c.name, p.bears(cut, w))
		}
		if w.from, w.asks = p.at(2, 0), false; p.bears(cut, w) != apart {
			t.Errorf("%s, by nobody: %d", c.name, p.bears(cut, w))
		}
	}
}

func TestSmallRules(t *testing.T) {
	testenv.Home(t)
	is := func(what string, got, want bool) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %v", what, got)
		}
	}
	dir := func(name string, bytes int64) *node { return &node{name: name, dir: true, bytes: bytes} }
	file := func(name string, bytes int64) *node { return &node{name: name, bytes: bytes} }
	for name, c := range map[string]struct {
		kids []*node
		want bool
	}{
		"a folder and something loose":   {[]*node{dir("a", 2e6), file("b", 1e5)}, true},
		"a small folder":                 {[]*node{dir("a", 5e5), file("b", 1e5)}, false},
		"a trifle":                       {[]*node{dir("a", 2e6), file("b", 1e4)}, false},
		"only folders":                   {[]*node{dir("a", 2e6), dir("b", 1e5)}, false},
		"only files":                     {[]*node{file("a", 2e6), file("b", 2e6)}, false},
		"only what was made last, alone": {nil, false},
	} {
		n := &node{kids: map[string]*node{}}
		for _, k := range c.kids {
			n.kids[k.name] = k
		}
		is(name, n.mixed(), c.want)
	}
	is("what was made last", (&node{lately: true}).mixed(), true)

	top := dir("p", 0)
	for name, c := range map[string]struct {
		n    *node
		want bool
	}{
		"in English, however long":   {dir("temp-recordings-of-monday", 0), true},
		"in Chinese":                 {dir("临时文件", 0), true},
		"a name with the word in it": {dir("临时抱佛脚的故事", 0), false},
		"a file":                     {file("temp.mp4", 0), false},
		"another folder":             {dir("web", 0), false},
	} {
		c.n.parent = top
		is(name, c.n.shed() == c.n, c.want)
	}

	turn := span{from: 1000, to: 2000, by: 1}
	for name, c := range map[string]struct {
		m    mention
		want bool
	}{
		"handed over then":  {mention{voice: final, session: 1, at: 1500}, true},
		"by another one":    {mention{voice: final, session: 2, at: 1500}, false},
		"later":             {mention{voice: final, session: 1, at: 2500}, false},
		"only spoken of":    {mention{voice: told, session: 1, at: 1500}, false},
		"at the very end":   {mention{voice: final, session: 1, at: 2000 + slack}, true},
		"just before it":    {mention{voice: final, session: 1, at: 1000 - slack}, true},
		"long before it is": {mention{voice: final, session: 1, at: 900}, false},
	} {
		is(name, (&node{said: []mention{c.m}}).handedIn(turn), c.want)
	}

	for name, want := range map[string]bool{"ab.mp4": false, "abcde.mp4": true, "春游.mp4": true, "春.mp4": false, "ab春.mp4": true} {
		c := cut{of: []*node{{name: name}}}
		is(name, c.titled(remark{text: "看看 " + strings.TrimSuffix(name, ".mp4")}), want)
		is(name+" is not named", c.titled(remark{text: "看看"}), false)
	}
	for text, want := range map[string]bool{"报名那个演示多长": true, "报名在哪": false, "演示多长": false} {
		is(text, (cut{of: []*node{{name: "报名演示.mp4"}}}).titled(remark{text: text}), want)
	}
	is("not all of a name", (cut{of: []*node{{name: "报名2.mp4"}}}).titled(remark{text: "报名在哪"}), false)
	near := &scene{tree: &tree{low: "c:/p/"}, homes: map[int]string{1: "c:/p/", 2: "c:/p/web/", 3: "c:/", 4: "c:/q/", 5: ""}}
	for by, want := range map[int]bool{1: true, 2: true, 3: true, 4: false, 5: false, 6: false} {
		is(near.homes[by]+" is near", near.near(by), want)
	}
	// A film is made anew under its own name, or under one that begins with it. If that
	// was there before, it is another one.
	for text, c := range map[string]struct {
		name string
		born int64
		want bool
	}{
		"itself": {"培训.mp4", 100, true}, "a second version": {"培训v2.mp4", 1000, true}, "the second part, which was there": {"培训2.mp4", 100, false}, "another one": {"报名.mp4", 1000, false},
	} {
		old := &node{name: "培训.mp4", born: 100, write: 100}
		f := &node{name: c.name, born: c.born, write: 1000}
		if c.name == old.name {
			old = f
		}
		is(text+" is made anew", (cut{films: []*node{old, f}, of: []*node{old}}).answers(remark{span: span{from: 990, to: 1010}}), c.want)
	}
	is("a name that says nothing", (cut{of: []*node{{name: "演示教程.mp4"}}}).titled(remark{text: "教程和演示"}), false)

	// Files of the same kind that somebody else may have put there.
	series := func(change func(k *node)) bool {
		n := dir("takes", 0)
		n.parent, n.alien, n.kids = top, 1, map[string]*node{}
		for i := range 3 {
			k := file(fmt.Sprintf("32-0%d.mp4", i+1), 5e6)
			k.parent, k.born, k.made = n, int64(10000+i*600), k.bytes
			n.kids[k.name] = k
		}
		k := n.kids["32-02.mp4"]
		k.made, k.alien = 0, 1
		change(k)
		return n.visitors()
	}
	is("one of a series", series(func(k *node) {}), false)
	is("of another series", series(func(k *node) { k.name = "x.mp4" }), true)
	is("one that is old", series(func(k *node) { k.ages = 1 }), true)
	is("changed later", series(func(k *node) { k.made = 1 }), true)
	is("long after the others", series(func(k *node) { k.born += 2 * pause }), true)
	is("long before the others", series(func(k *node) { k.born -= 2 * pause }), true)
	is("long after, and small", series(func(k *node) { k.born += 2 * pause; k.bytes = 1e5 }), false)
	for range 20 { // in whatever order they come
		is("one that fits, and one that does not", series(func(k *node) {
			o := file("x.mp4", 5e6)
			o.parent, o.alien = k.parent, 1
			k.parent.kids[o.name] = o
		}), true)
	}
	is("all of them are from elsewhere", series(func(k *node) {
		for _, o := range k.parent.kids {
			o.made, o.alien = 0, 1
		}
	}), true)
	is("the others were not made here", series(func(k *node) {
		for _, o := range k.parent.kids {
			o.made = 0
		}
	}), true)
	is("the others are folders", series(func(k *node) {
		for _, o := range k.parent.kids {
			o.dir = o != k
		}
	}), true)
	if shape("Take-07.mp4") != "take-00.mp0" || shape("a.mov") == shape("b.mov") || shape("a.mov") == "a.mov" {
		t.Error("shapes")
	}

	root := t.TempDir()
	s := &scene{tree: &tree{root: root}}
	for _, c := range []struct {
		name, text string
		want       bool
	}{
		{"list.txt", "ffconcat version 1.0\n\nfile 'a.mp4'\nduration 5\n", true},
		{"LIST2.TXT", "file 'a.mp4'\n", true},
		{"list.md", "file 'a.mp4'\n", false},
		{"notes.txt", "file 'a.mp4'\nthe second one is better\n", false},
		{"empty.txt", "\n", false},
		{"long.txt", strings.Repeat("file 'a.mp4'\n", 6000), false},
	} {
		if err := os.WriteFile(filepath.Join(root, c.name), []byte(c.text), 0600); err != nil {
			t.Fatal(err)
		}
		is(c.name, s.lists(&node{name: c.name, bytes: int64(len(c.text)), parent: top}), c.want)
	}
	is("a list that is gone", s.lists(&node{name: "gone.txt", bytes: 10, parent: top}), false)
}

// Whose the takes are, when no command names them.
func TestWhose(t *testing.T) {
	testenv.Home(t)
	for name, c := range map[string]struct {
		do   func(p *plot)
		want []int
	}{
		"a command names them":          {func(p *plot) {}, []int{1}},
		"one that names a file in them": {func(p *plot) { p.takes.kids["02.mp4"].said, p.takes.said = p.takes.said, nil }, []int{1}},
		"nobody, and one was at work":   {func(p *plot) { p.takes.said = nil }, []int{1}},
		"only much later":               {func(p *plot) { p.takes.said[0].at, p.takes.said[0].session = p.at(3, 0), 4 }, []int{1, 4}},
		"others at other times": {func(p *plot) {
			p.takes.said = nil
			p.turns = append(p.turns, span{from: p.at(-1, 0), to: p.at(-1, 10), by: 2}, span{from: p.at(1, 0), to: p.at(1, 10), by: 3})
		}, []int{1}},
		"spoken of": {func(p *plot) { p.takes.said[0].voice, p.takes.said[0].session = told, 5 }, []int{1}},
	} {
		p := newPlot()
		c.do(p)
		mine, _ := p.whose(p.takes)
		var got []int
		for by := range mine {
			got = append(got, by)
		}
		if slices.Sort(got); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// What is on the list already is not listed again, nor what another rule cleans.
func TestPartsAndTheRest(t *testing.T) {
	testenv.Home(t)
	path := `C:\p\temp\takes`
	for name, c := range map[string]struct {
		out  []Leaf
		skip func(string) bool
		want []string
	}{
		"alone":                     {nil, nil, []string{path}},
		"another rule cleans it":    {nil, func(p string) bool { return p == path }, nil},
		"another rule, elsewhere":   {nil, func(p string) bool { return p != path }, []string{path}},
		"it is listed":              {[]Leaf{{Path: path}}, nil, []string{path}},
		"the folder above is":       {[]Leaf{{Path: `C:\p\temp`}}, nil, []string{`C:\p\temp`}},
		"something in it is":        {[]Leaf{{Path: path + `\01.mp4`}}, nil, []string{path}},
		"one with a longer name is": {[]Leaf{{Path: path + `2`}}, nil, []string{path, path + `2`}},
	} {
		p := newPlot()
		p.put("temp/notes.bin", 1e5, p.began) // so that it is not all of temp
		var got []string
		for _, l := range p.parts(p.now, c.out, map[*node]bool{}, c.skip) {
			got = append(got, l.Path)
		}
		if slices.Sort(got); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}
