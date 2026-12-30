//go:build desktop

package gui

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/reminder"
	"github.com/zixin947/ajk/internal/trend"
	"github.com/zixin947/ajk/internal/update"
)

// Desktop says whether this build has the window and the menu bar icon.
const Desktop = true

//go:embed icons/tray.png
var trayIcon []byte

//go:embed icons/app-256.png
var appIcon []byte

// host owns the native side. Wails only opens windows here: the page and Go
// talk over the same HTTP handler a browser uses.
type host struct {
	app    *application.App
	main   *application.WebviewWindow
	panel  *application.WebviewWindow
	tray   *application.SystemTray
	api    *api
	notify *notifications.NotificationService
}

// The webview's own origins. The handler below is never on the network, so
// these are the only pages that can reach it; anything else is refused.
var shellOrigins = []string{"wails://wails", "wails://localhost", "http://wails.localhost", "https://wails.localhost"}

func (h *host) handler(core http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && !slices.Contains(shellOrigins, strings.ToLower(origin)) {
			problem(w, 403, "origin", "来源无效")
			return
		}
		r = r.Clone(r.Context())
		r.Host = "localhost"
		r.Header.Set("Origin", "http://localhost")
		if action, ok := strings.CutPrefix(r.URL.Path, "/shell/"); ok {
			if r.Method != "POST" || r.Header.Get("X-AJK-Token") != h.api.token {
				problem(w, 403, "csrf", "来源或令牌无效")
				return
			}
			h.shell(w, action)
			return
		}
		core.ServeHTTP(w, r)
	})
}

func (h *host) shell(w http.ResponseWriter, action string) {
	switch action {
	case "update":
		h.showUpdate()
	case "notes":
		h.api.mu.Lock()
		u := h.api.updateView()
		h.api.mu.Unlock()
		if u == nil || u.Version == "" {
			problem(w, 409, "update", "没有新版")
			return
		}
		if e := h.app.Browser.OpenURL(update.Notes(u.Version)); e != nil {
			problem(w, 500, update.Code(e), "无法打开")
			return
		}
	case "restart":
		if code := h.install(true); code != "" {
			status := 500
			if code == "busy" || code == "notReady" {
				status = 409
			}
			problem(w, status, code, "无法重新打开")
			return
		}
		reply(w, 200, object{})
		go h.app.Quit()
		return
	case "open":
		h.panel.Hide()
		h.show()
	case "quit":
		go h.app.Quit()
	case "folder":
		path, err := h.app.Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).AttachToWindow(h.main).PromptForSingleSelection()
		if err != nil {
			path = ""
		}
		reply(w, 200, object{"path": path})
		return
	default:
		problem(w, 404, "missing", "接口不存在")
		return
	}
	reply(w, 200, object{})
}

func (h *host) show() { h.main.Show().Focus() }

// cleaning reports a run in progress. Quitting then could leave a folder half
// deleted, so the app stays until the run is over.
// It is asked on the main thread, so it must never wait for a lock.
func (h *host) cleaning() bool { return h.api.cleaning.Load() }

var spoken = sync.OnceValue(systemLanguage)

func (h *host) chinese() bool {
	choice := ""
	if paths, err := appdir.Resolve(); err == nil {
		if cfg, err := paths.ReadConfig(); err == nil {
			choice = cfg.Preferences.Language
		}
	}
	if choice != "zh" && choice != "en" {
		choice = spoken()
	}
	return strings.HasPrefix(choice, "zh")
}

func (h *host) words(zh, en string) string {
	if h.chinese() {
		return zh
	}
	return en
}

func gigabytes(n int64) string {
	if n < 1e9 {
		return fmt.Sprintf("%d MB", n/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}

func RunApp(version string) error {
	h := &host{notify: notifications.New()}
	core, state := newHandler(Options{Version: version, Shell: "app"})
	h.api = state
	state.onGrowth = h.growth
	if app := update.Desktop(version); app != nil {
		state.up = &updater{app: app, updateState: updateState{Status: "idle"}, check: update.Check, prepare: app.Prepare}
	}
	h.app = application.New(application.Options{
		Name:        "AJK",
		Description: "Agent Junk Killer",
		Icon:        appIcon,
		Assets:      application.AssetOptions{Handler: h.handler(core), DisableLogging: true},
		Mac:         application.MacOptions{ActivationPolicy: application.ActivationPolicyRegular},
		Linux:       application.LinuxOptions{ProgramName: "ajk"},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "io.github.zixin947.ajk",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { h.show() },
		},
		ShouldQuit: func() bool {
			if h.cleaning() || h.swapping() {
				go h.show()
				return false
			}
			return true
		},
	})
	if bundled() {
		h.app.RegisterService(application.NewService(h.notify))
	}
	if localStar != nil {
		client := *localStar
		client.open = h.app.Browser.OpenURL
		state.starClient = &client
	}
	h.app.OnShutdown(func() { state.stopStar(); h.install(false) })
	h.windows()
	menu := h.menus()

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	h.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if state.up != nil {
			update.Code(state.up.app.Cleanup())
			go state.autoUpdates(ctx)
		}
		go h.watch(ctx, menu)
		go reminder.Run(ctx, h.remind)
	})
	h.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { h.show() })
	return h.app.Run()
}

func (h *host) windows() {
	h.main = h.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: "AJK", URL: "/",
		Width: 1080, Height: 740, MinWidth: 640, MinHeight: 480,
		BackgroundType: application.BackgroundTypeTransparent,
		Mac:            application.MacWindow{TitleBar: application.MacTitleBarHiddenInsetUnified, Backdrop: application.MacBackdropTranslucent},
	})
	// Closing only hides the window. AJK stays in the menu bar.
	h.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		h.api.stopStar()
		h.main.Hide()
	})
	h.panel = h.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "panel", Title: "AJK", URL: "/?mode=panel",
		Width: 340, Height: 404, Hidden: true, Frameless: true, AlwaysOnTop: true, DisableResize: true,
		HideOnEscape: true, HideOnFocusLost: true,
		BackgroundType: application.BackgroundTypeTranslucent,
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropTranslucent, CornerRadius: 12,
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces | application.MacWindowCollectionBehaviorFullScreenAuxiliary,
			WindowClass:        application.MacWindowClassPanel,
			PanelPreferences:   application.MacPanelPreferences{NonActivating: true},
		},
		Windows: application.WindowsWindow{HiddenOnTaskbar: true},
	})
	h.panel.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		h.panel.Hide()
	})
}

type trayMenu struct{ size, open, scan, upgrade, quit *application.MenuItem }

func (h *host) menus() trayMenu {
	if runtime.GOOS == "darwin" {
		menu := h.app.NewMenu()
		menu.AddRole(application.AppMenu)
		menu.AddRole(application.EditMenu)
		menu.AddRole(application.WindowMenu)
		h.app.Menu.Set(menu)
	}
	h.tray = h.app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		h.tray.SetTemplateIcon(trayIcon)
	} else {
		h.tray.SetIcon(appIcon)
	}
	menu := h.app.NewMenu()
	m := trayMenu{size: menu.Add("AJK").SetEnabled(false)}
	menu.AddSeparator()
	m.open = menu.Add(h.words("打开 AJK", "Open AJK")).OnClick(func(*application.Context) { h.show() })
	m.scan = menu.Add(h.words("立即扫描", "Scan now")).OnClick(func(*application.Context) { h.rescan() })
	menu.AddSeparator()
	m.upgrade = menu.Add("Update").SetHidden(true).OnClick(func(*application.Context) { h.showUpdate() })
	m.quit = menu.Add(h.words("退出 AJK", "Quit AJK")).OnClick(func(*application.Context) { h.app.Quit() })
	h.tray.SetMenu(menu)
	h.tray.AttachWindow(h.panel).WindowOffset(6)
	return m
}

func (h *host) rescan() {
	paths, err := appdir.Resolve()
	if err != nil {
		return
	}
	cfg, err := paths.ReadConfig()
	if err != nil {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	h.api.mu.Lock()
	defer h.api.mu.Unlock()
	h.api.begin(paths, cfg, home)
}

// watch keeps the menu bar's words in step with the last scan.
func (h *host) watch(ctx context.Context, m trayMenu) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	last, plans, previous := "", "", ""
	for {
		// Automatic clean-up works on its own clock. The page asks for the full
		// state only when told that something moved.
		if now := autoState(); now != plans {
			plans = now
			h.api.mu.Lock()
			h.api.rev++
			h.api.mu.Unlock()
		}
		h.api.mu.Lock()
		u := h.api.updateView()
		scanning, known, bytes := h.api.scan["status"] == "running", h.api.result != nil, int64(0)
		if known {
			bytes = h.api.result.ReclaimableBytes
		}
		h.api.mu.Unlock()
		label := ""
		if u != nil && u.Version != "" {
			label = fmt.Sprintf(h.words("更新到 %s…", "Update to %s…"), u.Version)
			if u.Status == "ready" {
				label = h.words("重新打开以更新", "Reopen to update")
			}
		}
		if previous != label {
			previous = label
			m.upgrade.SetLabel(label).SetHidden(label == "")
		}
		text := h.words("还没有扫描", "Not scanned yet")
		if scanning {
			text = h.words("正在扫描…", "Scanning…")
		} else if known {
			text = fmt.Sprintf(h.words("可以清理 %s", "%s to clean"), gigabytes(bytes))
		}
		if text != last {
			last = text
			m.size.SetLabel(text)
			m.open.SetLabel(h.words("打开 AJK", "Open AJK"))
			m.scan.SetLabel(h.words("立即扫描", "Scan now"))
			m.quit.SetLabel(h.words("退出 AJK", "Quit AJK"))
			h.tray.SetTooltip("AJK · " + text)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func autoState() string {
	paths, err := appdir.Resolve()
	if err != nil {
		return ""
	}
	cfg, err := paths.ReadConfig()
	if err != nil {
		return ""
	}
	s := reminder.Status(paths, cfg)
	return fmt.Sprint(s["lastRunAt"], s["nextRunAt"], s["skipped"], s["preview"])
}

func (h *host) growth(rows []trend.AgentGrowth) {
	if len(rows) == 0 {
		return
	}
	p, e := appdir.Resolve()
	if e != nil {
		return
	}
	reminder.NotifyGrowth(p, time.Now(), rows, func(a trend.AgentGrowth) bool {
		name := map[string]string{"claudecode": "Claude Code", "codex": "Codex", "cursor": "Cursor", "gemini": "Gemini CLI", "opencode": "OpenCode"}[a.Agent]
		if name == "" {
			name = a.Agent
		}
		kind := map[string]string{"images": h.words("图片", "images"), "downloads": h.words("下载件", "downloads"), "output": h.words("工具输出", "tool output"), "blob": h.words("临时文件", "temporary files"), "session": h.words("会话", "sessions"), "log": h.words("日志", "logs"), "snapshot": h.words("快照", "snapshots"), "vm": h.words("虚拟机", "virtual machines"), "database": h.words("数据库", "databases")}[a.StorageKind]
		if kind == "" {
			kind = h.words("其他数据", "other data")
		}
		title := growthTitle(name, a.Net, h.chinese())
		return h.tell("ajk-growth-"+a.Agent, title, fmt.Sprintf(h.words("从 %s 起，增长最多的是%s。", "Since %s, the largest increase was in %s."), a.Since.Local().Format("01-02 15:04"), kind))
	})
}

func (h *host) remind(u reminder.Update) {
	h.growth(u.Growth)
	switch {
	case u.Auto != nil:
		h.auto(u.Auto)
	case u.Err != nil:
		log.Println("reminder:", u.Err)
	case u.Notify && u.LowDisk:
		title := fmt.Sprintf(h.words("磁盘只剩 %s", "Only %s left on disk"), gigabytes(int64(u.Free)))
		if u.Disk != "" {
			title = fmt.Sprintf(h.words("%s 只剩 %s", "%s has only %s left"), u.Disk, gigabytes(int64(u.Free)))
		}
		h.tell("ajk-reminder", title,
			fmt.Sprintf(h.words("可以腾出 %s，都能重新生成。点开看看。", "%s can be freed, all of it can be made again."), gigabytes(u.Bytes)))
	case u.Notify:
		h.tell("ajk-reminder", fmt.Sprintf(h.words("可以腾出 %s", "%s can be freed"), gigabytes(u.Bytes)),
			h.words("都能重新生成，所在项目 7 天没有动过。点开看看。", "All of it can be made again, in projects idle for 7 days."))
	}
}

// auto speaks for the automatic clean-up. Confirm is what lets it go ahead a
// day later, so it is called only once the notice has really been posted.
func (h *host) auto(a *reminder.Auto) {
	switch a.Stage {
	case "preview":
		if h.tell("ajk-auto", fmt.Sprintf(h.words("明天会自动清理 %d 项", "Clean-up tomorrow, items: %d"), a.Items),
			fmt.Sprintf(h.words("约 %s，都能重新生成。点开查看或取消。", "About %s, all of it can be made again. Open AJK to see or cancel it."), gigabytes(a.Bytes))) {
			a.Confirm()
		}
	case "done":
		body := h.words("清理了哪些，历史里都有。", "History lists what was cleaned.")
		if a.Failed > 0 {
			body = fmt.Sprintf(h.words("%d 项没有清理，原因在历史里。", "Left alone: %d. History says why."), a.Failed)
		}
		h.tell("ajk-auto", fmt.Sprintf(h.words("已自动清理 %d 项，腾出约 %s", "Automatic clean-up freed about %[2]s"), a.Items, gigabytes(a.Bytes)), body)
		h.rescan()
	}
}

// tell posts a notification and says whether the system took it.
func (h *host) tell(id, title, body string) bool {
	if !bundled() {
		return false
	}
	if ok, err := h.notify.RequestNotificationAuthorization(); err != nil || !ok {
		return false
	}
	h.notify.OnNotificationResponse(func(notifications.NotificationResult) { h.show() })
	if err := h.notify.SendNotification(notifications.NotificationOptions{ID: id, Title: title, Body: body}); err != nil {
		log.Println("notification:", err)
		return false
	}
	return true
}
