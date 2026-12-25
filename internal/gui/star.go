package gui

import (
	"context"
	"net/http"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
)

const starURL = "https://github.com/zixin947/ajk"

type starClient struct {
	timeout  time.Duration
	fallback []string
	open     func(string) error
}

var localStar *starClient
var putStar func(context.Context, *starClient) bool

type starJob struct {
	cancel context.CancelFunc
	done   chan struct{}
	result starReply
}
type starReply struct {
	appdir.Star
	OK bool `json:"ok"`
}

func (a *api) stopStar() {
	a.mu.Lock()
	job := a.starring
	a.mu.Unlock()
	if job != nil {
		job.cancel()
		<-job.done
	}
}

// Called with a.mu held. Share an in-flight request without blocking the
// state endpoint or saving a stale copy of unrelated preferences.
func (a *api) starAction(w http.ResponseWriter, r *http.Request, p appdir.Paths, c appdir.Config, action string) {
	if localStar == nil {
		problem(w, 404, "missing", "接口不存在")
		return
	}
	s, valid := c.StarStatus()
	if !valid {
		problem(w, 500, "config", "配置不可读")
		return
	}
	client := a.starClient
	if client == nil {
		client = localStar
	}
	switch action {
	case "dismiss":
	case "open":
		a.mu.Unlock()
		err := client.open(starURL)
		a.mu.Lock()
		if err != nil {
			reply(w, 200, a.finishStar(p, s, false, false))
			return
		}
	case "star":
		if s.Starred {
			reply(w, 200, starReply{s, true})
			return
		}
		if job := a.starring; job != nil {
			a.mu.Unlock()
			select {
			case <-job.done:
				reply(w, 200, job.result)
			case <-r.Context().Done():
				reply(w, 200, starReply{s, false})
			}
			a.mu.Lock()
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), client.timeout)
		job := &starJob{cancel: cancel, done: make(chan struct{})}
		a.starring = job
		a.mu.Unlock()
		ok := putStar(ctx, client)
		cancel()
		a.mu.Lock()
		job.result = a.finishStar(p, s, true, ok)
		a.starring = nil
		close(job.done)
		reply(w, 200, job.result)
		return
	default:
		problem(w, 400, "action", "未知操作")
		return
	}
	reply(w, 200, a.finishStar(p, s, false, true))
}

func (a *api) finishStar(p appdir.Paths, previous appdir.Star, starred, ok bool) starReply {
	c, err := p.ReadConfig()
	s, valid := c.StarStatus()
	if err != nil || !valid {
		return starReply{previous, false}
	}
	if !ok {
		return starReply{s, false}
	}
	next := s
	if starred {
		next.Starred = true
	} else {
		next.Dismissed = true
	}
	if next != s {
		if p.SaveStar(c, next) != nil {
			return starReply{s, false}
		}
		a.rev++
	}
	return starReply{next, true}
}
