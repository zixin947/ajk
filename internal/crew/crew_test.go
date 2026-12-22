package crew

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestTasksThatAddTasks(t *testing.T) {
	c := New()
	var done atomic.Int64
	var grow func(int) func()
	grow = func(depth int) func() {
		return func() {
			done.Add(1)
			if depth > 0 {
				c.Add(grow(depth-1), grow(depth-1), grow(depth-1))
			}
		}
	}
	c.Add(grow(7))
	finished := make(chan struct{})
	go func() { c.Run(8); close(finished) }()
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("stuck")
	}
	if want := int64(3280); done.Load() != want {
		t.Fatal(done.Load(), want)
	}
}

func TestEach(t *testing.T) {
	seen := make([]atomic.Int32, 1000)
	Each(len(seen), func(i int) { seen[i].Add(1) })
	for i := range seen {
		if seen[i].Load() != 1 {
			t.Fatal(i, seen[i].Load())
		}
	}
	Each(0, func(int) { t.Fatal("nothing to do") })
}
