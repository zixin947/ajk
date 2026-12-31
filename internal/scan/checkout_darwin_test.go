package scan

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCheckoutInteractiveClock(t *testing.T) {
	h := sandbox(t)
	root := filepath.Join(h, "topic")
	mkdir(t, root)
	mkdir(t, filepath.Join(root, "target"))
	write(t, filepath.Join(root, "package.json"), "{}")
	old := time.Now().Add(-9 * 24 * time.Hour)
	now := time.Now()
	s := newScanner()
	s.ctx = t.Context()
	s.visited = map[string]bool{root: true}
	s.sessionContainers = map[string]bool{h: true}
	s.times = map[string]activity{h: {latest: now, work: now}, root: {latest: old, work: old}}
	s.result.Items = []Item{{Kind: Build, Path: filepath.Join(root, "target"), Project: Project{Root: root}, LinkedRoot: root, LastActivity: old, outputWork: old, Rebuildable: true, DefaultSelected: true, Size: Size{Status: "complete"}}}
	s.activity()
	if s.result.Items[0].DefaultSelected {
		t.Fatal("automatic selection expanded")
	}
	s.result.InteractiveDefaults(nil)
	if i := s.result.Items[0]; !i.DefaultSelected || !i.InteractiveOnly {
		t.Fatal(i.ProjectActivity, i.DefaultSelected, i.InteractiveOnly, i.Protected, i.Restore, i.LastActivity, i.interactiveIdle)
	}
}

func TestLockContent(t *testing.T) {
	if normalizedLock(`{"lockfileVersion":3,"packages":{"a":{"value":"\ud800"}}}`) != nil {
		t.Fatal("invalid surrogate accepted")
	}
	base := normalizedLock(`{"lockfileVersion":3,"packages":{"x":{"n":9007199254740992}}}`)
	if !reflect.DeepEqual(base, normalizedLock(`{"lockfileVersion":3,"packages":{"x":{"peer":true,"dev":false,"optional":true,"devOptional":false,"extraneous":true,"n":9007199254740992}}}`)) {
		t.Fatal("markers")
	}
	for _, s := range []string{`{"lockfileVersion":3,"packages":{"x":{"n":9007199254740993}}}`, `{"lockfileVersion":3,"packages":{"x":{"n":9007199254740992,"peer":"true"}}}`, `{"lockfileVersion":3,"packages":{"x":{"n":1,"n":9007199254740992}}}`, `{"lockfileVersion":3,"packages":{"x":{"n":9007199254740992}}}{}`} {
		if reflect.DeepEqual(base, normalizedLock(s)) {
			t.Fatal(s)
		}
	}
}

func TestLockMarkerLocations(t *testing.T) {
	for _, tc := range []struct {
		s       string
		allowed bool
	}{
		{`{"lockfileVersion":1,"dependencies":{"a":{"dependencies":{"b":{"dev":true}}}}}`, true},
		{`{"lockfileVersion":2,"packages":{"node_modules/a":{"optional":true}},"dependencies":{"a":{"peer":true}}}`, true},
		{`{"lockfileVersion":3,"packages":{"":{"dev":true}}}`, false},
		{`{"lockfileVersion":3,"packages":{"node_modules/a":{"peerDependenciesMeta":{"b":{"optional":true}}}}}`, false},
		{`{"lockfileVersion":3,"packages":{"a":{"list":[{"optional":true}]}}}`, false},
		{`{"lockfileVersion":3,"packages":{},"dependencies":{"a":{"dev":true}}}`, false},
		{`{"lockfileVersion":4,"packages":{"x":{"peer":true}}}`, false},
		{`{"packages":{"x":{"dev":true}}}`, false},
	} {
		a, b := normalizedLock(tc.s), normalizedLock(strings.ReplaceAll(tc.s, "true", "false"))
		if (a != nil && reflect.DeepEqual(a, b)) != tc.allowed {
			t.Error(tc.s)
		}
	}
}
