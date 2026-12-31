package leftover

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/klauspost/compress/zstd"

	"github.com/zixin947/ajk/internal/testenv"
)

// naming is a file that leads to something, in one of the many ways there are.
// In its text, $R$ is the project.
type naming struct{ name, file, text string }

// written is a text as some programs save it, if it begins with how.
func written(t *testing.T, text string) []byte {
	t.Helper()
	b := []byte(text)
	if rest, ok := strings.CutPrefix(text, "UTF16:"); ok {
		b = []byte{0xff, 0xfe}
		for _, u := range utf16.Encode([]rune(rest)) {
			b = append(b, byte(u), byte(u>>8))
		}
	}
	if rest, ok := strings.CutPrefix(text, "GZIP:"); ok {
		var out bytes.Buffer
		z := gzip.NewWriter(&out)
		z.Write([]byte(rest))
		z.Close()
		b = out.Bytes()
	}
	if rest, ok := strings.CutPrefix(text, "ZSTD:"); ok {
		z, err := zstd.NewWriter(nil)
		if err != nil {
			t.Fatal(err)
		}
		b = z.EncodeAll([]byte(rest), nil)
	}
	if rest, ok := strings.CutPrefix(text, "GBK:"); ok {
		u := utf16.Encode([]rune(rest))
		b = make([]byte, 4*len(u))
		n, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("WideCharToMultiByte").Call(936, 0, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, 0)
		if n == 0 {
			t.Fatal(err)
		}
		b = b[:n]
	}
	return b
}

// Whatever leads to a place keeps it, and the folder it is in. The first of
// each list leads nowhere.
func TestWhatLeadsThere(t *testing.T) {
	testenv.Home(t)
	big := strings.Repeat("<p>data:image/png;base64,AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA</p>\n", 5000)
	for _, c := range []struct {
		files  map[string]float64
		run    string
		stays  []string // none of these may be listed
		naming []naming
	}{
		{map[string]float64{`temp\sdk.zip`: 12, `temp\pack\a.dll`: 12}, `curl -L https://example.com/sdk.zip -o temp/sdk.zip && python unpack.py --out temp/pack`, []string{"temp", `temp\pack`}, []naming{
			{"nothing", "x.log", ""},
			{"a library has the name of a call", "run.py", "ROOT = Path(__file__).parent\nPACK = ROOT / 'temp' / 'pack'"},
			{"big html", "报告.html", big + "<img src=\"temp/pack/a.dll\">"},
			{"big md", "报告.md", big + "[x](temp/pack/a.dll)"},
			{"bat plain", "run.bat", "cd /d %~dp0\r\nstart \"\" temp\\pack\\a.dll"},
			{"bat pushd", "run.bat", "pushd \"%~dp0temp\"\r\ncall pack\\a.dll"},
			{"bat cd /d temp", "run.bat", "cd /d %~dp0temp\r\npack\\a.dll"},
			{"bat set part", "run.bat", "set DIR=temp\r\n\"%~dp0%DIR%\\pack\\a.dll\""},
			{"bat set part2", "run.bat", "set \"DIR=temp\"\r\n\"%DIR%\\pack\\a.dll\""},
			{"bat set full", "run.bat", "set PACK=%~dp0temp\\pack\r\n\"%PACK%\\a.dll\""},
			{"bat CD", "run.bat", "\"%CD%\\temp\\pack\\a.dll\""},
			{"bat up", "tools\\run.bat", "\"%~dp0..\\temp\\pack\\a.dll\""},
			{"bat up slash", "tools\\run.bat", "\"%~dp0\\..\\temp\\pack\\a.dll\""},
			{"bat cd up", "tools\\run.bat", "cd /d %~dp0..\r\nstart temp\\pack\\a.dll"},
			{"bat setlocal root", "tools\\run.bat", "for %%I in (\"%~dp0..\") do set \"ROOT=%%~fI\"\r\n\"%ROOT%\\temp\\pack\\a.dll\""},
			{"bat delayed", "run.bat", "\"!ROOT!\\temp\\pack\\a.dll\""},
			{"bat for var", "run.bat", "for %%f in (temp\\pack\\*.dll) do copy %%f dist"},
			{"bat PATH", "run.bat", "set PATH=%~dp0temp\\pack;%PATH%\r\ncc.exe"},
			{"bat env ref", "run.bat", "\"%~dp0temp\\%NAME%\\a.dll\""},
			{"bat no ext", "run.bat", "\"%~dp0temp\\pack\\a\" -v"},
			{"bat caret", "run.bat", "copy ^\r\n temp\\pack\\a.dll ^\r\n dist"},
			{"ps1 joinpath", "run.ps1", "& (Join-Path $PSScriptRoot 'temp\\pack\\a.dll')"},
			{"ps1 joinpath bare", "run.ps1", "& (Join-Path $PSScriptRoot temp\\pack\\a.dll)"},
			{"ps1 nested join", "run.ps1", "$p = Join-Path (Join-Path $PSScriptRoot 'temp') 'pack'\n& \"$p\\a.dll\""},
			{"ps1 join 7", "run.ps1", "$p = Join-Path $PSScriptRoot 'temp' 'pack' 'a.dll'"},
			{"ps1 pipe join", "run.ps1", "$p = Join-Path $PSScriptRoot 'temp' | Join-Path -ChildPath 'pack'"},
			{"ps1 var folder", "run.ps1", "$temp = Join-Path $PSScriptRoot 'temp'\n& \"$temp\\pack\\a.dll\""},
			{"ps1 var folder2", "run.ps1", "$temp = \"$PSScriptRoot\\temp\"\n& \"$temp\\pack\\a.dll\""},
			{"ps1 setlocation", "run.ps1", "Set-Location \"$PSScriptRoot\\temp\"\n.\\pack\\a.dll"},
			{"ps1 split up", "tools\\run.ps1", "$Root = Split-Path $PSScriptRoot -Parent\n& \"$Root\\temp\\pack\\a.dll\""},
			{"ps1 combine", "run.ps1", "[IO.Path]::Combine($PSScriptRoot, 'temp', 'pack', 'a.dll')"},
			{"ps1 -f", "run.ps1", "& ('{0}\\temp\\pack\\a.dll' -f $PSScriptRoot)"},
			{"ps1 plus", "run.ps1", "& ($PSScriptRoot + '\\temp\\pack\\a.dll')"},
			{"ps1 method", "run.ps1", "& \"$($MyInvocation.MyCommand.Path | Split-Path)\\temp\\pack\\a.dll\""},
			{"ps1 utf16", "run.ps1", "UTF16:& \"$PSScriptRoot\\temp\\pack\\a.dll\""},
			{"vbs amp", "run.vbs", "dir = fso.GetParentFolderName(WScript.ScriptFullName)\nsh.Run \"\"\"\" & dir & \"\\temp\\pack\\a.dll\"\"\", 0"},
			{"vbs full", "run.vbs", "sh.Run \"$R$\\temp\\pack\\a.dll\", 0"},
			{"py Path", "run.py", "HERE = Path(__file__).parent\np = HERE / 'temp' / 'pack' / 'a.dll'"},
			{"py Path two steps", "run.py", "TEMP = Path(__file__).parent / 'temp'\nPACK = TEMP / 'pack'\nDLL = PACK / 'a.dll'"},
			{"py join two steps", "run.py", "TEMP = os.path.join(HERE, 'temp')\nPACK = os.path.join(TEMP, 'pack')"},
			{"py join lines", "run.py", "p = os.path.join(\n    HERE,\n    'temp',\n    'pack',\n    'a.dll',\n)"},
			{"py Path lines", "run.py", "p = (\n    HERE\n    / 'temp'\n    / 'pack'\n    / 'a.dll'\n)"},
			{"py plus", "run.py", "p = os.path.dirname(__file__) + '/temp/pack/a.dll'"},
			{"py plus back", "run.py", "p = os.getcwd() + '\\\\temp\\\\pack\\\\a.dll'"},
			{"py fstring", "run.py", "p = f'{ROOT}/temp/pack/a.dll'"},
			{"py fstring call", "run.py", "p = f'{os.getcwd()}/temp/pack/a.dll'"},
			{"py fstring part", "run.py", "p = f'temp/{name}/a.dll'"},
			{"py format", "run.py", "p = '{}/temp/pack/a.dll'.format(ROOT)"},
			{"py percent", "run.py", "p = '%s/temp/pack/a.dll' % ROOT"},
			{"py Path()/", "run.py", "p = Path('temp') / 'pack' / 'a.dll'"},
			{"py joinpath", "run.py", "p = ROOT.joinpath('temp', 'pack', 'a.dll')"},
			{"py syspath", "run.py", "sys.path.insert(0, os.path.join(HERE, 'temp/pack'))"},
			{"py chdir", "run.py", "os.chdir('temp')\nopen('pack/a.dll')"},
			{"py import", "run.py", "from temp.pack import a"},
			{"py const mix", "run.py", "p = os.path.join(HERE, 'temp', PACK_NAME, 'a.dll')"},
			{"js join", "run.js", "const p = path.join(__dirname, 'temp', 'pack', 'a.dll')"},
			{"js plus", "run.js", "const p = __dirname + '/temp/pack/a.dll'"},
			{"js tpl", "run.js", "const p = `${__dirname}/temp/pack/a.dll`"},
			{"js tpl call", "run.js", "const p = `${process.cwd()}/temp/pack/a.dll`"},
			{"js require", "run.js", "require('./temp/pack/a')"},
			{"js resolve up", "tools\\run.js", "path.resolve(__dirname, '..', 'temp', 'pack', 'a.dll')"},
			{"js url", "tools\\run.mjs", "new URL('../temp/pack/a.dll', import.meta.url)"},
			{"html src abs", "index.html", "<img src=\"/temp/pack/a.dll\">"},
			{"sh dir var", "run.sh", "DIR=\"$(cd \"$(dirname \"$0\")\" && pwd)\"\n\"$DIR/temp/pack/a.dll\""},
			{"sh quoted var", "run.sh", "\"$DIR\"/temp/pack/a.dll"},
			{"sh nested", "run.sh", "\"$(cd \"$(dirname \"$0\")\" && pwd)/temp/pack/a.dll\""},
			{"sh default", "run.sh", "\"${ROOT:-.}/temp/pack/a.dll\""},
			{"sh cd", "run.sh", "cd temp && ./pack/a.dll"},
			{"sh var part", "run.sh", "T=temp\n./$T/pack/a.dll"},
			{"json config", "config.json", "{\"dir\": \"temp\\\\pack\"}"},
			{"json paths", "paths.json", "{\"dir\": \"temp/pack\"}"},
			{"json other", "timeline.json", "{\"clips\": [\"temp/pack/a.dll\"]}"},
			{"env", ".env", "PACK_DIR=temp/pack"},
			{"makefile", "Makefile", "all:\n\t./temp/pack/a.dll"},
			{"dockerfile", "Dockerfile", "COPY temp/pack /opt"},
			{"iss", "setup.iss", "Source: \"temp\\pack\\*\"; DestDir: \"{app}\""},
			{"ahk", "run.ahk", "Run, %A_ScriptDir%\\temp\\pack\\a.dll"},
			{"reg", "add.reg", "@=\"$R$\\temp\\pack\\a.dll\""},
			{"m3u", "list.m3u8", "temp/pack/a.dll"},
			{"txt readme", "使用说明.txt", "双击 temp\\pack\\a.dll 打开"},
			{"txt full", "使用说明.txt", "双击 $R$\\temp\\pack\\a.dll 打开"},
			{"txt concat", "concat.txt", "file 'temp/pack/a.dll'"},
			{"rst", "readme.rst", "see `temp/pack/a.dll`_"},
			{"README noext", "README", "see temp/pack/a.dll"},
			{"csv", "清单.csv", "a,temp/pack/a.dll"},
			{"md rootlink", "说明.md", "[x](/temp/pack/a.dll)"},
			{"md docs", "docs\\说明.md", "[x](../temp/pack/a.dll)"},
			{"md far up", "docs\\动作\\24.md", "输入 tick。[背面](<../../temp/pack/a.dll>) · [正面](x)"},
			{"md code", "说明.md", "双击 `temp\\pack\\a.dll`"},
			{"md file url", "说明.md", "[x](file:///$R$/temp/pack/a.dll)"},
			{"md in passing", "test\\说明.md", "[x](../temp/pack/a.dll)"},
			{"md in 对比", "验证\\报告.md", "证据见 [x](../temp/pack/a.dll)"},
			{"ipynb", "a.ipynb", "{\"source\": [\"p = os.path.join(ROOT, \\\"temp\\\", \\\"pack\\\", \\\"a.dll\\\")\"]}"},
			{"ipynb plain", "a.ipynb", "{\"source\": [\"p = \\\"temp/pack/a.dll\\\"\"]}"},
			{"cs plus", "a.cs", "var p = AppContext.BaseDirectory + @\"\\temp\\pack\\a.dll\";"},
			{"cs combine", "a.cs", "Path.Combine(AppContext.BaseDirectory, \"temp\", \"pack\", \"a.dll\")"},
			{"cs combine lines", "a.cs", "Path.Combine(\n  root,\n  \"temp\",\n  \"pack\")"},
			{"toml", "a.toml", "path = \"temp/pack\""},
			{"utf16 md", "说明.md", "UTF16:证据见 [x](temp/pack/a.dll)"},
			{"vbs plain", "启动.vbs", "sh.Run \"temp\\pack\\a.dll\", 0"},
			{"pyw", "run.pyw", "open('temp/pack/a.dll')"},
			{"psd1", "m.psd1", "RequiredAssemblies = 'temp\\pack\\a.dll'"},
			{"tex", "论文.tex", "\\includegraphics{temp/pack/a.dll}"},
			{"mts", "vite.config.mts", "import x from './temp/pack/a.dll'"},
			{"scss", "a.scss", "src: url('temp/pack/a.dll')"},
			{"mcp.json", ".mcp.json", "{\"command\": \"temp/pack/a.dll\"}"},
			{"tsconfig", "tsconfig.json", "{\"include\": [\"temp/pack\"]}"},
			{"requirements", "requirements.txt", "-e ./temp/pack"},
			{"cmakelists", "CMakeLists.txt", "add_subdirectory(temp/pack)"},
			{"bat ROOT then no slash", "run.bat", "set ROOT=%~dp0\r\n\"%ROOT%temp\\pack\\a.dll\""},
			{"bat ROOT quoted no slash", "run.bat", "set \"ROOT=%~dp0\"\r\nset \"PACK=%ROOT%temp\\pack\"\r\n\"%PACK%\\a.dll\""},
			{"bat for dir", "run.bat", "for %%d in (temp) do %%d\\pack\\a.dll"},
			{"ps1 workdir", "run.ps1", "Start-Process pack\\a.dll -WorkingDirectory temp"},
			{"ps1 hashtable", "run.ps1", "$c = @{ Dir = 'temp' }\n& \"$($c.Dir)\\pack\\a.dll\""},
			{"ps1 foreach folder", "run.ps1", "Get-ChildItem temp -Recurse -Filter *.dll | Copy-Item -Destination dist"},
			{"py dict", "run.py", "CFG = {'dir': 'temp', 'dll': 'pack/a.dll'}\np = os.path.join(CFG['dir'], CFG['dll'])"},
			{"py cwd kw", "run.py", "subprocess.run(['pack/a.dll'], cwd='temp')"},
			{"py walk", "run.py", "for d, _, fs in os.walk('temp'): pack(d, fs)"},
			{"py Path rglob", "run.py", "for p in Path('temp').rglob('*.dll'): load(p)"},
			{"py argparse default", "run.py", "ap.add_argument('--dir', default='temp')"},
			{"py const single", "run.py", "SRC = 'temp'\nshutil.copytree(SRC, 'dist')"},
			{"py wrapped str", "run.py", "p = ('temp'\n     '/pack/a.dll')"},
			{"js cwd", "run.js", "spawn('./pack/a.dll', { cwd: 'temp' })"},
			{"js static", "server.js", "app.use(express.static('temp'))"},
			{"js const obj", "run.js", "const dirs = { temp: 'temp' }\nfs.readFileSync(`${dirs.temp}/pack/a.dll`)"},
			{"cjs", "vite.config.cjs", "module.exports = { root: './temp/pack' }"},
			{"svelte", "App.svelte", "<img src=\"temp/pack/a.dll\">"},
			{"spec", "app.spec", "a = Analysis(['main.py'], datas=[('temp/pack', 'pack')])"},
			{"pth", "env\\Lib\\site-packages\\x.pth", "$R$\\temp\\pack"},
			{"env.local", ".env.local", "PACK_DIR=temp/pack"},
			{"justfile", "justfile", "run:\n  ./temp/pack/a.dll"},
			{"Procfile", "Procfile", "web: temp/pack/a.dll --port 80"},
			{"bash ext", "run.bash", "./temp/pack/a.dll"},
			{"gltf", "场景.gltf", "{\"images\":[{\"uri\":\"temp/pack/a.dll\"}]}"},
			{"mtl", "场景.mtl", "map_Kd temp/pack/a.dll"},
			{"svg", "海报.svg", "<image href=\"temp/pack/a.dll\"/>"},
			{"kdenlive", "片头.kdenlive", "<property name=\"resource\">$R$/temp/pack/a.dll</property>"},
			{"otio", "片头.otio", "{\"target_url\": \"$R$/temp/pack/a.dll\"}"},
			{"prproj", "片头.prproj", "GZIP:<FilePath>$R$\\temp\\pack\\a.dll</FilePath>"},
			{"aep", "片头.aep", "RIFX\x00\x01{\"fullpath\":\"$R$\\\\temp\\\\pack\\\\a.dll\"}\x00"},
			{"blend", "场景.blend", "BLENDER-v300\x00\x00//temp\\pack\\a.dll\x00"},
			{"blend, packed", "场景.blend", "ZSTD:BLENDER-v300\x00\x00//temp\\pack\\a.dll\x00"},
			{"blend, below", "工程\\片头\\场景.blend", "BLENDER-v300\x00\x00//..\\..\\temp\\pack\\a.dll\x00"},
			{"max, two bytes", "场景.max", "UTF16:$R$\\temp\\pack\\a.dll"},
			{"deep draft json", "工程\\剪映\\片头\\草稿\\draft_content.json", "{\"path\": \"$R$/temp/pack/a.dll\"}"},
			{"big json", "draft_content.json", "{\"pad\": \"" + strings.Repeat("x", 300<<10) + "\", \"path\": \"$R$/temp/pack/a.dll\"}"},
			{"big json, relative", "timeline.json", "{\"pad\": \"" + strings.Repeat("x", 300<<10) + "\", \"path\": \"temp/pack/a.dll\"}"},
			{"big json, coded", "timeline.json", "{\"pad\": \"" + strings.Repeat("x", 300<<10) + "\", \"path\": \"tem%70/pack/a.dll\"}"},
			{"big js", "bundle.js", "/*" + strings.Repeat("x", 300<<10) + "*/ load('$R$/temp/pack/a.dll')"},
			{"json escaped slash", "timeline.json", `{"clip": "temp\/pack\/a.dll"}`},
			{"up inside", "tools\\run.bat", "\"%~dp0..\\tools\\..\\temp\\pack\\a.dll\""},
			{"yaml single", "config.yaml", "model_dir: temp"},
			{"json single", "config.json", "{\"runtime\": \"temp\"}"},
			{"toml single", "a.toml", "data_dir = \"temp\""},
			{"env single", ".env", "DATA_DIR=temp"},
			{"gha", "a.yml", "- run: ./pack/a.dll\n  working-directory: temp"},
			{"md single", "说明.md", "运行前确认 `temp` 文件夹还在，程序要读它。"},
			{"claude.md", "CLAUDE.md", "- `temp` 文件夹不要删"},
			{"compiler flags", "Makefile", "app: main.c\n\tgcc -Itemp/pack/include -Ltemp/pack -lsdk main.c"},
			{"compiler flags, windows", "build.bat", "cl /Itemp\\pack main.c"},
			{"compiler flags, kept", "platformio.ini", "build_flags = -Itemp/pack"},
			{"godot", "main.tscn", "[ext_resource type=\"PackedScene\" path=\"res://temp/pack/a.dll\" id=\"1\"]"},
			{"typescript", "main.ts", "import x from '@/temp/pack/a.dll'"},
			{"a server here", "start.bat", "start http://localhost:8000/temp/pack/index.html"},
			{"go embed", "a.go", "//go:embed temp\nvar b embed.FS"},
			{"go embed all", "a.go", "//go:embed all:temp\nvar b embed.FS"},
			{"cs concat", "a.cs", "var dir = \"temp\"; var p = Path.Combine(dir, \"pack\", \"a.dll\");"},
			{"make var", "Makefile", "T := temp\nall:\n\t./$(T)/pack/a.dll"},
			{"iss src", "setup.iss", "#define Src \"temp\"\n[Files]\nSource: \"{#Src}\\pack\\*\"; DestDir: \"{app}\""},
			{"nsi", "a.nsi", "!define T temp\nFile /r \"${T}\\pack\\*.*\""},
			{"url", "打开.url", "[InternetShortcut]\r\nURL=file:///$R$/temp/pack/a.dll"},
		}},
		{map[string]float64{`app\unpacked\python.exe`: 12, `app\视频.mp4`: 25}, `curl -L https://example.com/py.zip -o app/py.zip && tar -xf app/py.zip -C app/unpacked`, []string{"app", `app\unpacked`}, []naming{
			{"nothing", "x.log", ""},
			{"nested bat cd up", "app\\scripts\\start.bat", "cd /d %~dp0..\r\nunpacked\\python.exe main.py"},
			{"nested bat direct", "app\\scripts\\start.bat", "\"%~dp0..\\unpacked\\python.exe\" main.py"},
			{"nested ps1 root", "app\\scripts\\start.ps1", "$Root = Split-Path $PSScriptRoot -Parent\n& \"$Root\\unpacked\\python.exe\""},
			{"nested py parent.parent", "app\\scripts\\start.py", "ROOT = Path(__file__).resolve().parent.parent\nexe = ROOT / 'unpacked' / 'python.exe'"},
			{"nested py dirname", "app\\scripts\\start.py", "ROOT = os.path.dirname(os.path.dirname(__file__))\nexe = os.path.join(ROOT, 'unpacked', 'python.exe')"},
			{"nested js", "app\\src\\start.js", "path.join(__dirname, '..', 'unpacked', 'python.exe')"},
			{"nested json cwd", "app\\.vscode\\launch.json", "{\"program\": \"${workspaceFolder}/unpacked/python.exe\"}"},
			{"sibling bat", "app\\start.bat", "\"%~dp0unpacked\\python.exe\" main.py"},
			{"sibling var", "app\\start.bat", "set PY=unpacked\r\n\"%PY%\\python.exe\" main.py"},
			{"sibling ps1 var", "app\\start.ps1", "$rt = Join-Path $PSScriptRoot 'unpacked'\n& \"$rt\\python.exe\""},
			{"sibling py var", "app\\start.py", "RT = HERE / 'unpacked'\nEXE = RT / 'python.exe'"},
			{"root py var", "start.py", "RT = HERE / 'app' / 'unpacked'\nEXE = RT / 'python.exe'"},
			{"root py var app", "start.py", "APP = HERE / 'app'\nEXE = APP / 'unpacked' / 'python.exe'"},
			{"root bat cd", "start.bat", "cd /d %~dp0app\r\nunpacked\\python.exe main.py"},
			{"root bat pushd", "start.bat", "pushd app\r\nunpacked\\python.exe main.py\r\npopd"},
		}},
		{map[string]float64{`工具\编译器\cc.exe`: 12}, `curl -L https://example.com/sdk.zip -o temp/sdk.zip && tar -xf temp/sdk.zip -C 工具/编译器`, []string{"工具", `工具\编译器`}, []naming{
			{"nothing", "x.log", ""},
			{"utf8 bat", "启动.bat", "\"%~dp0工具\\编译器\\cc.exe\""},
			{"gbk bat", "启动.bat", "GBK:@echo off\r\n\"%~dp0工具\\编译器\\cc.exe\""},
			{"gbk cd bat", "启动.bat", "GBK:cd /d %~dp0工具\r\nstart \"\" 编译器\\cc.exe"},
			{"gbk vbs", "启动.vbs", "GBK:sh.Run \"工具\\编译器\\cc.exe\""},
			{"gbk ps1", "启动.ps1", "GBK:& \"$PSScriptRoot\\工具\\编译器\\cc.exe\""},
			{"gbk txt", "说明.txt", "GBK:双击 工具\\编译器\\cc.exe"},
			{"gbk ini", "a.ini", "GBK:path=工具\\编译器"},
			{"utf16 ps1", "启动.ps1", "UTF16:& \"$PSScriptRoot\\工具\\编译器\\cc.exe\""},
			{"utf8 var", "启动.ps1", "$t = Join-Path $PSScriptRoot '工具'\n& \"$t\\编译器\\cc.exe\""},
			{"json u", "config.json", "{\"dir\": \"\\u5de5\\u5177/\\u7f16\\u8bd1\\u5668\"}"},
		}},
	} {
		for _, n := range c.naming {
			// A Chinese text is one on an English Windows, too.
			if strings.HasPrefix(n.text, "GBK:") {
				c.naming = append(c.naming, naming{n.name + ", in English", n.file, n.text})
			}
		}
		for _, n := range c.naming {
			// One after the other, or it would all lie on the disk at once.
			t.Run(n.name, func(t *testing.T) {
				if strings.HasSuffix(n.name, ", in English") {
					set(t, 1252)
				}
				j := newJob(t, "claudecode")
				j.run(c.run)
				for name, mb := range c.files {
					j.put(name, mb)
				}
				j.write(n.file, n.text)
				for _, name := range []string{"path", "root", "join"} { // a library may hold any name
					j.write(`env\Lib\site-packages\`+name+".py", "x = 1")
				}
				listed := false
				for _, l := range j.find(old, nil) {
					rel, _ := filepath.Rel(j.root, l.Path)
					listed = listed || slices.Contains(c.stays, rel)
				}
				if listed != (n.name == "nothing") {
					t.Errorf("listed %v: %s", listed, n.text[max(0, len(n.text)-200):])
				}
			})
		}
	}
}

// A path that ends in a way that is known leads to those files, and one that does
// not to all that is there.
func TestPathsThatGoOn(t *testing.T) {
	testenv.Home(t)
	for text, want := range map[string][]string{
		`x = 1`:                    {"temp"},
		`p = ROOT / "temp" / name`: {},
		`p = ROOT / "temp" / (name + "-log.json")`:                 {`temp\a.zip`}, // made in one go, and in use
		`p = ROOT / "temp" / f"{name}.zip"`:                        {},
		`p = os.path.join(ROOT, "temp", name, "a.dll")`:            {`temp\a.zip`},
		`p = os.path.join(ROOT, "temp", name), "a.dll"`:            {},
		`p = os.path.join(ROOT, "temp", "gone", "x.txt")`:          {`temp\a.zip`},
		`p = os.path.join(ROOT, "temp", "*.zip")`:                  {}, // made in one go, and one part is needed
		`p = os.path.join(ROOT, "temp", "*")`:                      {},
		`T = ROOT / "temp"` + "\n" + `for n in names: open(T / n)`: {},
	} {
		t.Run("", func(t *testing.T) {
			j := newJob(t, "claudecode")
			j.run(`mkdir temp && curl -L https://example.com/a.zip -o temp/a.zip && tar -xf temp/a.zip -C temp/pack`)
			j.put(`temp\a.zip`, 16)
			j.put(`temp\pack\a.dll`, 12)
			j.write("run.py", text)
			got := []string{}
			for _, l := range j.find(old, nil) {
				rel, _ := filepath.Rel(j.root, l.Path)
				got = append(got, rel)
			}
			if slices.Sort(got); !slices.Equal(got, want) {
				t.Errorf("%s: listed %q, want %q", text, got, want)
			}
		})
	}
}

// What a library or a large package says by the way is not about the project.
func TestWhatLibrariesSay(t *testing.T) {
	testenv.Home(t)
	for _, c := range []struct {
		name, file string
		full, pack bool
		want       []string
	}{
		{"a library", `env\Lib\site-packages\pil\image.py`, false, false, []string{"build"}},
		{"a library that was told", `env\Lib\site-packages\pil\config.py`, true, false, nil},
		{"a package", `tools\blender\scripts\image.py`, false, true, []string{"build"}},
		{"a package that was told", `tools\blender\scripts\image.py`, true, true, nil},
		{"a few files", `tools\blender\scripts\image.py`, false, false, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			j := newJob(t, "claudecode")
			j.run(`mkdir build && make -C build && curl -L https://example.com/b.zip -o b.zip && tar -xf b.zip -C tools/blender`)
			for _, name := range []string{"1.bin", "2.bin"} {
				j.put(`build\`+name, 6)
			}
			if c.pack {
				for i := range 300 {
					p := filepath.Join(j.root, "tools", "blender", "data", string(rune('a'+i/26))+string(rune('a'+i%26))+".dat")
					if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(p, make([]byte, 5000), 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.Chtimes(p, time.Time{}, time.Now().Add(-300*24*time.Hour)); err != nil {
						t.Fatal(err)
					}
				}
			}
			text := "open('build/1.bin')"
			if c.full {
				text = "open('$R$/build/1.bin')"
			}
			j.write(c.file, text)
			j.end("好了。")
			j.expect(j.find(old, nil), c.want...)
		})
	}
}

// A shortcut holds its target in a way of its own.
func TestShortcut(t *testing.T) {
	testenv.Home(t)
	wide := func(s string) (b []byte) {
		for _, u := range utf16.Encode([]rune(s)) {
			b = append(b, byte(u), byte(u>>8))
		}
		return b
	}
	page := []byte("J:\\film\\tools\\x.exe\x00")
	for name, b := range map[string][]byte{
		"one byte":     append([]byte("L\x00\x00\x00\x01\x14\x02"), page...),
		"two":          append([]byte("L\x00\x00\x00"), wide(`J:\film\tools\x.exe`)...),
		"two, odd":     append([]byte("L\x00\x00"), wide(`J:\film\tools\x.exe`)...),
		"two, Chinese": append([]byte("L\x00\x00"), wide(`..\电影 J:\film\tools\x.exe`)...),
	} {
		if got := shortcut(b); !strings.Contains(got, `J:\film\tools\x.exe`) {
			t.Errorf("%s: %q", name, got)
		}
	}
	for page, want := range map[uint32]string{936: "工具", 65001: "工具", 1252: "¹¤¾ß"} {
		set(t, page)
		if got := Decode([]byte{0xb9, 0xa4, 0xbe, 0xdf}); got != want {
			t.Errorf("%d: %q", page, got)
		}
	}
}

// set makes this computer one of another country.
func set(t *testing.T, page uint32) {
	was := codePage
	codePage = func() uint32 { return page }
	t.Cleanup(func() { codePage = was })
}
