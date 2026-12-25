package dupes

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// inTools unpacks parts below tools, after they were downloaded as dl\t.zip.
func inTools(b *box, form func(testing.TB, ...part) []byte, parts ...part) {
	b.put("dl/t.zip", form(b.t, parts...), 0)
	for _, p := range parts {
		b.put("tools/"+p.name, p.content, 3)
	}
}

// zipOf makes a ZIP of two files in s after them. The folder holds one more.
func zipOf(b *box) string {
	parts := []part{{"s/1.mp4", b.data(11)}, {"s/2.mp4", b.data(3)}}
	for i, p := range parts {
		b.put(p.name, p.content, i)
	}
	b.put("s/own.txt", []byte("own"), 2)
	return b.put("s.zip", stored(b.t, parts...), 5)
}

func TestArchives(t *testing.T) {
	run(t, []trap{
		{"tool equals its smaller ZIP", func(b *box) {
			inTools(b, packed, part{"t/a.bin", append(b.data(6), make([]byte, 5*kb)...)}, part{"t/b.bin", append(b.data(5), make([]byte, 2*kb)...)})
		}, []string{"tools"}, func(t *testing.T, units map[string]*Unit) {
			why(Equal, true)(t, units)
			if u := units["tools"]; !u.Alt || u.AltBytes >= u.Bytes || u.AltBytes < 11*kb {
				t.Errorf("%+v", u)
			}
		}},
		{"own note in the unpacked tool: only the ZIP may go", func(b *box) {
			inTools(b, stored, part{"t/a.bin", b.data(11)}, part{"t/b.bin", b.data(3)})
			b.put("tools/t/my-notes.txt", []byte("mine"), 5)
		}, []string{"dl/t.zip"}, func(t *testing.T, units map[string]*Unit) {
			why(Unpacked, false)(t, units)
			if u := units["dl/t.zip"]; filepath.Base(u.Keep) != "t" || u.Alt {
				t.Errorf("%+v", u)
			}
		}},
		{"the same with a ZIP written in one go", func(b *box) {
			inTools(b, packed, part{"t/a.bin", b.data(11)}, part{"t/b.bin", b.data(3)})
			b.put("tools/t/my-notes.txt", []byte("mine"), 5)
		}, []string{"dl/t.zip"}, why(Unpacked, false)},
		{"a ZIP with more than the folder", func(b *box) {
			v := part{"clip/a.bin", b.data(11)}
			b.put(v.name, v.content, 0)
			b.put("all.zip", stored(b.t, v, part{"clip/b.bin", b.data(3)}), 5)
		}, []string{"clip"}, func(t *testing.T, units map[string]*Unit) {
			why(Inside, true)(t, units)
			if units["clip"].Alt {
				t.Error("the ZIP holds more and may not go")
			}
		}},
		{"a folder, a later copy of it and a ZIP: the first folder stays", func(b *box) {
			parts := []part{{"1.mp4", b.data(11)}, {"2.mp4", b.data(3)}}
			// The copy comes first in the listing.
			for _, p := range parts {
				b.put("src/"+p.name, p.content, 0)
				b.put("a-copy/"+p.name, p.content, 5)
			}
			b.put("src.zip", stored(b.t, parts...), 7)
		}, []string{"a-copy", "src.zip"}, func(t *testing.T, units map[string]*Unit) {
			for name, u := range units {
				if filepath.Base(u.Keep) != "src" || u.Choice != (name == "src.zip") || u.Choice && u.Alt {
					t.Errorf("%s keeps %s", name, u.Keep)
				}
			}
		}},
		{"damaged ZIP proves nothing", func(b *box) {
			inTools(b, stored, part{"t/a.bin", b.data(11)}, part{"t/b.bin", b.data(3)})
			z, err := os.ReadFile(b.path("dl/t.zip"))
			must(b.t, err)
			z[6*kb] ^= 1
			b.put("dl/t.zip", z, 0)
		}, nil, nil},
		{"no pieces out of a folder that is mostly a copy", func(b *box) {
			parts := []part{{"a/1.png", b.data(11)}, {"b/2.png", b.data(11)}, {"c/3.png", b.data(11)}}
			for _, p := range parts {
				b.put("ref-r2/"+p.name, p.content, 0)
			}
			b.put("ref-r2/own.txt", b.data(1), 0)
			b.put("ref-r2/own.csv", b.data(1), 0)
			b.now("r3.zip", stored(b.t, append(parts, part{"d/4.png", b.data(11)})...))
		}, nil, nil},
		{"a part of an unpacked tool", func(b *box) {
			parts := []part{{"tool/plug/bin64/a.pdb", b.data(11)}, {"tool/plug/x.txt", []byte("doc")}, {"tool/readme.md", b.data(30)}}
			for _, p := range parts {
				b.put("apps/"+p.name, p.content, 3)
			}
			b.now("d/tool.zip", stored(b.t, parts...))
			b.put("apps/tool/readme.md", b.data(30), 6)
		}, nil, nil},
		{"no false alarm for an unpacked archive with a twin", func(b *box) {
			parts := []part{{"t/a.mp4", b.data(11)}, {"t/b.mp4", b.data(3)}}
			for _, p := range parts {
				b.put("u/"+p.name, p.content, 0)
			}
			z := stored(b.t, parts...)
			b.now("d/t.zip", z)
			b.now("kn/t.zip", z)
			b.knows("kn")
		}, []string{"d/t.zip"}, why(Packed, true)},
		{"a ZIP made here of what was there: packed", func(b *box) {
			zipOf(b)
		}, []string{"s.zip"}, why(Packed, true)},
		{"a ZIP copied here after the files: unpacked", func(b *box) {
			stamp(b.t, zipOf(b), time.Time{}, b.when(-9000))
		}, []string{"s.zip"}, why(Unpacked, false)},
		{"a project copied as a whole, the ZIP last: unpacked", func(b *box) {
			names := []string{b.path("s/1.mp4"), b.path("s/2.mp4"), b.path("s/own.txt"), zipOf(b)}
			for i := range 3 {
				names = append(names, b.path(fmt.Sprintf("n%d.txt", i)))
			}
			for _, p := range names {
				stamp(b.t, p, time.Time{}, b.when(-9000))
			}
		}, []string{"s.zip"}, why(Unpacked, false)},
		{"a ZIP made before work began here: unpacked", func(b *box) {
			zipOf(b)
			for i := range 3 {
				b.put(fmt.Sprintf("n%d.txt", i), []byte("later"), 8)
			}
			for _, name := range []string{"s/1.mp4", "s/2.mp4", "s/own.txt"} {
				stamp(b.t, b.path(name), time.Time{}, b.when(-9000))
			}
		}, []string{"s.zip"}, why(Unpacked, false)},
		{"a ZIP with a second link", func(b *box) {
			v := b.data(11)
			b.put("a.mp4", v, 0)
			must(b.t, os.Link(b.now("l.zip", stored(b.t, part{"a.mp4", v})), b.path("l2.zip")))
		}, nil, nil},
	})

	t.Run("ZIP twice and unpacked: one full copy stays", func(t *testing.T) {
		b := newBox(t)
		v := part{"t/a.bin", b.data(11)}
		b.now("dl/t.zip", stored(t, v))
		b.now("t-again.zip", stored(t, v))
		b.put("u/t/a.bin", v.content, 3)
		if len(b.find()) != 2 {
			t.Error(b.show())
		}
		b.cleanAll()
	})
	t.Run("unpacked after the first look", func(t *testing.T) {
		b := newBox(t)
		v := part{"t/a.mp4", b.data(11)}
		b.now("t.zip", stored(t, v))
		b.lists()
		b.put("w/t/a.mp4", v.content, 3)
		if len(b.find()) != 1 {
			t.Error(b.show())
		}
		b.cleanAll()
	})
	// An archive is read from 1 MB on, however much a thing has to be worth.
	t.Run("a ZIP from 1 MB on", func(t *testing.T) {
		b := newBox(t)
		b.o.least = 2 << 20
		for name, own := range map[string]int{"read": 1100, "not-read": 900} {
			p := part{name + "/a.bin", append(b.data(own), make([]byte, 2<<20)...)}
			b.put(p.name, p.content, 0)
			b.put(name+".zip", packed(t, p), 5)
		}
		b.lists("read")
	})
}

// Each ZIP here has b.mp4, which lies beside it, but may hold more that no list
// of its entries shows. Then it stays.
func TestArchiveHoldsMore(t *testing.T) {
	v := append(noise("b.mp4", 11*kb), make([]byte, 9*kb)...)
	junk := noise("junk", 20000)
	entry := func(h zip.FileHeader, form []byte) func(*zip.Writer) {
		return func(w *zip.Writer) { h.Name = "b.mp4"; raw(t, w, &h, v, form) }
	}
	plain := entry(zip.FileHeader{}, v)
	for _, c := range []struct {
		name string
		zip  []byte
		goes bool
	}{
		{"an ordinary ZIP", zipped(t, "", plain), true},
		{"an ordinary packed ZIP", zipped(t, "", entry(zip.FileHeader{Method: zip.Deflate}, deflated(t, v))), true},
		{"a ZIP with a comment", zipped(t, "my only note", plain), false},
		{"two ZIPs joined into one", append(stored(t, part{"a.mp4", noise("a.mp4", 4*kb)}), zipped(t, "", plain)...), false},
		{"bytes in front of a ZIP", append(noise("image", kb), zipped(t, "", plain)...), false},
		{"bytes hidden behind packed content", zipped(t, "", entry(zip.FileHeader{Method: zip.Deflate}, append(deflated(t, v), junk...))), false},
		{"a large extra field", zipped(t, "", entry(zip.FileHeader{Extra: append([]byte{0x77, 0x77, 0x60, 0xea}, noise("extra", 60000)...)}, v)), false},
		{"bytes hidden in an empty entry", zipped(t, "", func(w *zip.Writer) {
			plain(w)
			raw(t, w, &zip.FileHeader{Name: "empty", Method: zip.Deflate}, nil, append(deflated(t, nil), junk...))
		}), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			b.put("b.mp4", v, -5)
			b.put("c.zip", c.zip, 0)
			// It must not stay only because it cannot be read at all.
			if m, strict, err := members(t.Context(), b.path("c.zip"), func(int64) bool { return true }); err != nil || len(m) == 0 || strict != c.goes {
				t.Error(len(m), strict, err)
			}
			if c.goes {
				b.lists("c.zip")
			} else {
				b.lists()
			}
		})
	}
	t.Run("a ZIP64 record of size -12", func(t *testing.T) {
		b := newBox(t)
		z := zipped(t, "", plain)
		end := bytes.LastIndex(z, []byte("PK\x05\x06"))
		record := binary.LittleEndian.AppendUint64([]byte("PK\x06\x06"), ^uint64(11))
		b.put("b.mp4", v, -5)
		b.put("h.zip", slices.Concat(z[:end], record, make([]byte, 44), z[end:]), 0)
		hangs := time.AfterFunc(15*time.Second, func() { panic("a ZIP64 record of size -12: hangs") })
		defer hangs.Stop()
		b.lists()
	})
	t.Run("two entries of one name in a ZIP", func(t *testing.T) {
		b := newBox(t)
		w := part{"u/w.mp4", b.data(3)}
		b.put("u/v.mp4", v, 0)
		b.put(w.name, w.content, 0)
		b.now("d.zip", stored(t, part{"u/v.mp4", v}, part{"u/v.mp4", b.data(2)}, w))
		b.lists()
	})
	t.Run("two entries of one name, spelled differently", func(t *testing.T) {
		b := newBox(t)
		b.put("u/v.mp4", v, 0)
		b.now("d.zip", stored(t, part{"./v.mp4", v}, part{"v.mp4", []byte("other")}))
		b.lists()
	})
}

// The RARs in testdata were made with WinRAR 5.91 of s\1.mp4 and s\2.mp4, which
// hold noise of 1100 bytes made from their names, as in unpackedRAR:
//
//	rar a -r -m0 plain.rar s
//	rar a -r -m0 -znote.txt comment.rar s    with "my note 00" in note.txt
//	rar a -r -m0 -rr5 -qo+ records.rar s
//	rar a -r -m0 -v1000b set.rar s
//	rar a -r -m0 -os stream.rar s            with a stream s\1.mp4:ERRORS
func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	must(t, err)
	return b
}

// unpackedRAR has the content of the RARs lying in s.
func unpackedRAR(t *testing.T) *box {
	b := newBox(t)
	b.o.least = 1000
	for _, name := range []string{"s/1.mp4", "s/2.mp4"} {
		b.put(name, noise(name, 1100), 0)
	}
	return b
}

func TestRAR(t *testing.T) {
	t.Run("RAR whose files are all unpacked, folder has more", func(t *testing.T) {
		b := unpackedRAR(t)
		b.now("s.rar", fixture(t, "plain.rar"))
		b.put("s/3.mp4", b.data(1), 9)
		why(Packed, true)(t, b.lists("s.rar"))
	})
	t.Run("RAR and folder hold the same", func(t *testing.T) {
		b := unpackedRAR(t)
		b.now("s.rar", fixture(t, "plain.rar"))
		b.find()
		if len(b.r.Units) != 1 {
			t.Error(b.show())
		}
		b.cleanAll()
	})
	t.Run("RAR, one byte changed on disk since", func(t *testing.T) {
		b := unpackedRAR(t)
		b.now("s.rar", fixture(t, "plain.rar"))
		v := noise("s/1.mp4", 1100)
		v[500] ^= 1
		b.put("s/1.mp4", v, 0)
		b.lists()
	})
	t.Run("a RAR with recovery and quick open records is fine", func(t *testing.T) {
		b := unpackedRAR(t)
		b.now("s.rar", fixture(t, "records.rar"))
		b.put("s/3.mp4", b.data(1), 9)
		b.lists("s.rar")
	})
	// holdsMore finds nothing, though the RAR is sound.
	holdsMore := func(t *testing.T, rar []byte) {
		t.Helper()
		b := unpackedRAR(t)
		b.now("s.rar", rar)
		b.put("s/3.mp4", b.data(1), 9)
		if m, strict, err := members(t.Context(), b.path("s.rar"), func(int64) bool { return true }); err != nil || len(m) < 2 || strict {
			t.Error(len(m), strict, err)
		}
		b.lists()
	}
	t.Run("a RAR with a stream called ERRORS", func(t *testing.T) { holdsMore(t, fixture(t, "stream.rar")) })
	t.Run("bytes behind a RAR", func(t *testing.T) {
		holdsMore(t, append(fixture(t, "plain.rar"), "my only note"...))
	})
	t.Run("24 RARs with comments", func(t *testing.T) {
		for i := range 24 {
			t.Run(fmt.Sprint(i), func(t *testing.T) { holdsMore(t, noted(t, i)) })
		}
	})
	t.Run("a RAR in volumes, one of them copied", func(t *testing.T) {
		b := unpackedRAR(t)
		for i := 1; i < 4; i++ {
			b.now(fmt.Sprintf("s.part%d.rar", i), fixture(t, fmt.Sprintf("set.part%d.rar", i)))
		}
		b.now("o/x.rar", fixture(t, "set.part2.rar"))
		for name := range b.find() {
			if strings.Contains(name, "part") || name == "s" {
				t.Error(b.show())
			}
		}
		b.cleanAll()
	})
}

// noted is comment.rar with another number in the comment. The block of the
// comment ends with its checksum, method, system and name, then comes the text.
func noted(t testing.TB, n int) []byte {
	t.Helper()
	b := fixture(t, "comment.rar")
	at := bytes.Index(b, []byte("CMTmy note 00\x00"))
	if at < 21 || b[at-17] != 19 {
		t.Fatal("not the block that was expected")
	}
	text := b[at+3 : at+14]
	copy(text[8:], fmt.Sprintf("%02d", n))
	le := binary.LittleEndian
	le.PutUint32(b[at-8:], crc32.ChecksumIEEE(text))
	le.PutUint32(b[at-21:], crc32.ChecksumIEEE(b[at-17:at+3]))
	return b
}
