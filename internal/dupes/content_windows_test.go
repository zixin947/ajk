package dupes

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/leftover"
)

func contentScan(b *box) []leftover.Review {
	b.t.Helper()
	b.settle()
	v, err := leftover.Look(b.t.Context(), []string{b.root}, nil)
	must(b.t, err)
	f, err := survey(b.t.Context(), b.root, b.o)
	must(b.t, err)
	f.guess()
	slices.SortFunc(f.files, func(a, b *file) int { return strings.Compare(a.low, b.low) })
	return f.contentReviews(b.t.Context(), v, nil, f.reviewProtection())
}

func TestLocalContentProof(t *testing.T) {
	t.Run("renamed files in a larger tree", func(t *testing.T) {
		b := newBox(t)
		a, x := b.data(40), b.data(13)
		b.put("scratch/bundle/one.dat", a, 0)
		b.put("scratch/bundle/nested/two.dat", x, 0)
		b.put("release/old/one.dat", a, 0)
		b.put("release/old/nested/renamed.dat", x, 0)
		b.put("release/old/extra.dat", b.data(90), 0)
		got := contentScan(b)
		if len(got) != 1 || got[0].Evidence != "sameTree" || got[0].Matched != 2 || got[0].Peer != b.path("release/old") {
			t.Fatal(got)
		}
	})
	t.Run("samples are not proof", func(t *testing.T) {
		b := newBox(t)
		x := b.data(3 * kb)
		y := slices.Clone(x)
		y[700*kb]++
		b.put("one.txt", x, 0)
		b.put("two.txt", y, 0)
		if got := contentScan(b); len(got) != 0 {
			t.Fatal(got)
		}
		b.put("two.txt", x, 0)
		got := contentScan(b)
		if len(got) != 1 || got[0].Evidence != "sameFiles" || got[0].Bytes != int64(len(x)) {
			t.Fatal(got)
		}
	})
	t.Run("hard links are not copies", func(t *testing.T) {
		b := newBox(t)
		x := b.put("a.txt", b.data(14), 0)
		must(t, os.Link(x, b.path("b.txt")))
		if got := contentScan(b); len(got) != 0 {
			t.Fatal(got)
		}
	})
	t.Run("archive with later additions", func(t *testing.T) {
		b := newBox(t)
		x, y := b.data(25), b.data(14)
		b.put("published.zip", stored(t, part{"result/one.bin", x}, part{"result/two.bin", y}), 0)
		b.put("result/one.bin", x, 0)
		b.put("result/two.bin", y, 0)
		b.put("result/new.bin", b.data(39), 5)
		if got := contentScan(b); len(got) != 1 || got[0].Evidence != "archiveMembers" || got[0].Matched != 2 {
			t.Fatal(got)
		}
		b.put("result/one.bin", b.data(25), 5)
		if got := contentScan(b); len(got) != 0 {
			t.Fatal("only size and names match", got)
		}
	})
}
