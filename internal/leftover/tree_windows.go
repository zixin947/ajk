package leftover

import (
	"context"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// node is a file or a folder with all that is in it.
type node struct {
	name     string
	parent   *node
	kids     map[string]*node // by lower case name
	dir      bool
	bytes    int64
	files    int
	born     int64 // the entry itself, in seconds
	first    int64 // of the files inside
	last     int64
	write    int64 // the latest write inside
	odd      bool  // links or unreadable parts inside
	repo     bool  // holds .git, itself or below
	said     []mention
	kinds    [kindCount]int64 // bytes by kind of file
	ages     int64            // bytes older than their arrival here
	made     int64            // bytes that arrived while an agent worked
	by       [workCount]int64 // bytes that arrived during such a command
	twin     int64            // bytes in files that have a namesake of the same size
	docs     int              // times other texts name it, or what is in it
	needs    int              // the same, by a path that leads there
	cited    int              // the same, by a report or a note
	away     int              // times anything but what lies in the same temporary folder names it, or a project of some program does
	lone     int              // times a script puts a path to it together with parts nobody can tell
	aimed    bool             // something outside of the temporary folder it is in, or is, takes all of it
	open     bool             // something goes on from here to anything inside, or takes all of it
	late     bool             // a text that was not read, since there are so many
	far      bool             // its content is not on this disk
	own      int              // files an agent wrote by hand
	pinned   int              // names that ask for it to stay
	signed   bool             // a file right in here asks for all of it
	lately   bool             // it holds what an agent made last, in one of the sessions
	alien    int              // files that somebody else put there, or changed
	lines    map[line]int64   // see heirs
	runs     bool             // that is a program somebody can start
	shown    []span           // turns of an agent that named this folder at the end
	uses     []use            // when somebody used it
	keys     int              // keys, databases and trained models, which may be the only ones
	orders   []span           // when an agent worked on it, sorted by start
	outputs  []span           // calls with this particular output, not just a reference
	executed bool             // the agent ran this program as a command
	ran      bool             // this node or a descendant was run
	ways     []int64          // when it only named something in it, sorted
	named    int64            // when it got its name from an agent, or 0
	strays   int              // files that nothing it did explains
	aside    bool             // called like a place for what is not needed for long
	built    bool             // or like one where something is built
	shared   bool             // and like nothing else, so that anybody may use it
	under    bool             // in one of those
	gifts    []span           // when one named it, or a film in here, and not as what a film was made of

	delivered  bool            // listed in an explicit output or checksum manifest
	imported   bool            // a local module resolved from an import statement
	original   bool            // this path is under an input or backup name
	hasSource  bool            // this entry or a descendant may be original material
	pathUsed   bool            // a durable reference enters this path from outside
	walkers    []*node         // durable scripts or settings consuming this directory
	childHeads map[string]bool // possible first words of direct children
}

// tie is a text that names a place.
type tie struct{ from, to *node }

// path is relative to the root, whose path is ".".
func (n *node) path() string {
	if n.parent == nil {
		return "."
	}
	var parts []string
	for ; n.parent != nil; n = n.parent {
		parts = append(parts, n.name)
	}
	slices.Reverse(parts)
	return filepath.Join(parts...)
}

// up goes from n to the top of the project, without that. n may be nil.
func (n *node) up() iter.Seq[*node] {
	return func(yield func(*node) bool) {
		for d := n; d != nil && d.parent != nil && yield(d); d = d.parent {
		}
	}
}

// above is up without n itself.
func (n *node) above() iter.Seq[*node] { return n.parent.up() }

func (n *node) depth() int {
	d := 0
	for ; n.parent != nil; n = n.parent {
		d++
	}
	return d
}

func (n *node) holds(other *node) bool {
	for ; other != nil; other = other.parent {
		if other == n {
			return true
		}
	}
	return false
}

// scripted says that a folder holds a script or a note right at its top or one
// level down, and not one that came with a download: somebody's work.
func (n *node) scripted() bool {
	if !n.dir {
		return false
	}
	return n.script(2)
}

func (n *node) script(levels int) bool {
	for _, k := range n.kids {
		if !k.dir && k.ages == 0 && byHand(k) {
			return true
		}
		if k.dir && levels > 1 && !wordsOf(k.name)[building] && k.script(levels-1) {
			return true
		}
	}
	return false
}

// piece says that n is a thing of its own: the agent named it when it made it.
// What it only came upon later is a part of something, like one file of an
// unpacked program.
func (n *node) piece() bool {
	if wordsOf(n.name)[passing] || n.parent != nil && n.parent.parent != nil && wordsOf(n.parent.name)[passing] {
		return true
	}
	for _, m := range n.said {
		if m.voice != wrote && m.voice != user && m.voice < stay && (n.depth() == 1 || m.at <= n.first+120) {
			return true
		}
	}
	return false
}

// whole says that a folder arrived in one piece, such as an unpacked program.
// It is taken or left as one.
func (n *node) whole() bool {
	if !n.dir || n.bytes == 0 {
		return false
	}
	quick := n.last-n.first <= 600 && n.kinds[program]*2 >= n.bytes
	return n.ages*10 >= n.bytes*8 || quick
}

func stamps(i fs.FileInfo) (born, write int64) {
	write = i.ModTime().Unix()
	if d, ok := i.Sys().(*syscall.Win32FileAttributeData); ok {
		return d.CreationTime.Nanoseconds() / 1e9, write
	}
	return write, write
}

// distant says that a file is only listed here and kept somewhere else.
func distant(i fs.FileInfo) bool {
	d, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&(windows.FILE_ATTRIBUTE_OFFLINE|windows.FILE_ATTRIBUTE_RECALL_ON_OPEN|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS) != 0
}

const day = int64(24 * time.Hour / time.Second)

// crowd is how many entries of one root are kept in mind.
const crowd = 600_000

func grow(ctx context.Context, dir string, n *node, count *int, links *[]string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		n.odd = true
	}
	n.kids = make(map[string]*node, len(entries))
	for _, e := range entries {
		if *count++; ctx.Err() != nil || *count > crowd {
			n.odd = true
			return
		}
		info, err := e.Info()
		if err != nil || !e.IsDir() && !e.Type().IsRegular() {
			n.odd = true
			if to, err := os.Readlink(filepath.Join(dir, e.Name())); err == nil {
				if !filepath.IsAbs(to) {
					to = filepath.Join(dir, to)
				}
				*links = append(*links, to)
			}
			continue
		}
		born, write := stamps(info)
		k := &node{name: e.Name(), parent: n, dir: e.IsDir(), born: born}
		k.original = n.original
		kind := kindOf(k.name)
		switch {
		case k.dir:
			k.original = k.original || inputName(k.name)
		case kind == source:
			// A script called process_inputs.py need not be an input.
			k.original = k.original || wordsOf(k.name)[bygone]
		case kind == media || kind == picture || kind == model:
			// A raw media directory may contain the only camera originals.
			// A downloaded data/raw table is not such evidence.
			k.original = k.original || inputName(k.name) || k.isIn("raw")
		}
		k.hasSource = k.original && !k.dir
		if strings.EqualFold(k.name, ".git") {
			n.repo = true
		}
		if k.dir {
			grow(ctx, filepath.Join(dir, k.name), k, count, links)
		} else {
			k.bytes, k.files, k.first, k.last, k.write, k.far = info.Size(), 1, born, born, write, distant(info)
			k.kinds[kind] = k.bytes
			if write < born-day {
				k.ages = k.bytes
			}
		}
		n.kids[strings.ToLower(k.name)] = k
		n.hasSource = n.hasSource || k.hasSource
		n.bytes += k.bytes
		n.files += k.files
		n.odd, n.repo = n.odd || k.odd, n.repo || k.repo
		n.ages += k.ages
		for i := range k.kinds {
			n.kinds[i] += k.kinds[i]
		}
		if k.files > 0 {
			if n.first == 0 || k.first < n.first {
				n.first = k.first
			}
			n.last, n.write = max(n.last, k.last), max(n.write, k.write)
		}
	}
}

// each calls f for n and everything in it.
func (n *node) each(f func(*node)) {
	f(n)
	for _, k := range n.kids {
		k.each(f)
	}
}

type kind int

const (
	other kind = iota
	program
	media
	picture
	model
	data
	source
	text
	archive
	office
	kindCount
)

var kinds = map[string]kind{}

func init() {
	for k, list := range map[kind]string{
		program: "dll exe lib obj pdb o a so dylib pyd winmd h hpp inl node bin ilk exp res nupkg whl jar class pyc msi cab asar pak tlog idb pch wasm sys",
		media:   "mp4 mov avi mkv webm wav mp3 flac m4a gif ogg m4v ogv oga opus aac wma wmv flv f4v mpg mpeg m2ts vob 3gp aiff aif mxf mka m4b mid midi amr braw r3d srt ass vtt lrc",
		picture: "png jpg jpeg webp bmp tga dds exr hdr tif tiff svg ico heic heif avif jxl jp2 psd psb ai xcf kra clip cr2 cr3 nef arw dng raf orf rw2",
		model:   "fbx glb gltf obj3d blend blend1 vmd pmx pmd bvh uasset umap uexp ubulk qxanim qxmesh psk psa ply stl usd usdz abc npz npy pt safetensors onnx gguf",
		data:    "json jsonl csv tsv xml yaml yml db sqlite sqlite3 parquet log map lock toml ini dat",
		source:  "py ps1 psm1 bat cmd sh js ts tsx jsx mjs cjs cs go rs c cc cpp java kt lua rb php sql html css vue ipynb shader usf ush vbs wsf pyw psd1 mts cts scss less ahk iss nsi mk",
		text:    "md txt rst tex",
		archive: "zip rar 7z gz tgz xz bz2 zst tar iso",
		office:  "docx xlsx pptx pdf doc xls ppt docm xlsm rtf odt ods odp epub mobi azw3 djvu ofd wps et dps pages numbers key",
	} {
		for _, x := range strings.Fields(list) {
			kinds["."+x] = k
		}
	}
}

// setting says that a file tells a program where to find things.
func setting(name string) bool {
	name = strings.ToLower(name)
	switch filepath.Ext(name) {
	case ".yaml", ".yml", ".toml", ".ini", ".cfg", ".conf", ".config", ".csproj", ".vcxproj", ".fsproj", ".sln", ".slnx", ".props", ".targets", ".cmake", ".gradle", ".pri", ".uproject", ".uplugin", ".code-workspace", ".lnk", ".url", ".env", ".reg", ".m3u", ".m3u8", ".desktop":
		return true
	case ".json", ".xml", ".txt":
		for _, w := range []string{"config", "settings", "package.json", "launch.json", "tasks.json", "manifest", "cmakelists", "project", "requirements", "concat", "paths", "mcp"} {
			if strings.Contains(name, w) {
				return true
			}
		}
	case "":
		return name == "makefile" || name == "dockerfile"
	}
	return false
}

// data that holds no text, or only tells what was.
func mute(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".log", ".map", ".lock", ".db", ".sqlite", ".sqlite3", ".parquet", ".dat":
		return true
	}
	return false
}

// byItself says that a system or a program leaves such files wherever it goes.
func byItself(name string) bool {
	switch strings.ToLower(name) {
	case "desktop.ini", "thumbs.db", ".ds_store":
		return true
	}
	return kindOf(name) == program || strings.EqualFold(filepath.Ext(name), ".log")
}

func kindOf(name string) kind {
	name = strings.ToLower(name)
	if strings.HasSuffix(name, "model.bin") { // what was trained, and no program
		return model
	}
	return kinds[filepath.Ext(name)]
}
