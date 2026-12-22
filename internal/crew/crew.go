// Package crew runs work that finds more work, such as walking folders.
package crew

import (
	"context"
	"runtime"
	"sync"
)

// Crew hands out the newest task first, so one tree is finished before the
// next is started and the list of waiting tasks stays short.
type Crew struct {
	mu    sync.Mutex
	wake  *sync.Cond
	tasks []func()
	busy  int
}

func New() *Crew {
	c := &Crew{}
	c.wake = sync.NewCond(&c.mu)
	return c
}

// Size is how many tasks run at once. Reading folders waits on the disk more
// than on the processor, but a laptop should stay usable meanwhile.
func Size() int { return min(max(runtime.NumCPU(), 4), 12) }

func (c *Crew) Add(tasks ...func()) {
	if len(tasks) == 0 {
		return
	}
	c.mu.Lock()
	c.tasks = append(c.tasks, tasks...)
	c.mu.Unlock()
	c.wake.Broadcast()
}

// Run returns when every task, and every task those added, is done.
func (c *Crew) Run(workers int) { c.RunContext(context.Background(), workers) }

// RunContext discards pending tasks on cancellation and joins active workers.
func (c *Crew) RunContext(ctx context.Context, workers int) {
	var wg sync.WaitGroup
	for range max(workers, 1) {
		wg.Go(func() {
			for {
				c.mu.Lock()
				for len(c.tasks) == 0 && c.busy > 0 {
					c.wake.Wait()
				}
				if ctx.Err() != nil || len(c.tasks) == 0 {
					c.mu.Unlock()
					c.wake.Broadcast()
					return
				}
				last := len(c.tasks) - 1
				task := c.tasks[last]
				c.tasks[last] = nil
				c.tasks = c.tasks[:last]
				c.busy++
				c.mu.Unlock()
				task()
				c.mu.Lock()
				c.busy--
				c.mu.Unlock()
				c.wake.Broadcast()
			}
		})
	}
	wg.Wait()
}

// Each runs do for 0 to n-1.
func Each(n int, do func(int)) {
	c := New()
	for i := n - 1; i >= 0; i-- {
		c.Add(func() { do(i) })
	}
	c.Run(min(n, Size()))
}
