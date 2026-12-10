// Command climenole-app is the app of climenole on Wails v3: an item in the
// menu bar that serves the MCP tools of climenole on 127.0.0.1:7320, and
// tells the notifications of Claude with the notification center, a banner
// at the top right of the screen, a flash of the edges of the screen, a sound
// and a voice. Banners and flashes are panels that do not take the focus, so
// that they never take the keys from what the user is typing in.
package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	notify "github.com/ikawaha/climenole/gen/notify"
	"github.com/ikawaha/climenole/internal/config"
	"github.com/ikawaha/climenole/internal/forward"
	"github.com/ikawaha/climenole/internal/server"
	"github.com/ikawaha/climenole/internal/service"
)

//go:embed assets
var assets embed.FS

// recentItems is how many notifications the menu shows.
const recentItems = 8

// app holds the windows, the item in the menu bar and the service.
type app struct {
	wails *application.App
	svc   *service.Service
	notes *notifications.NotificationService
	set   *settings
	texts texts
	addr  string

	banner  *bannerWindow
	todo    *todoWindow
	todos   *todoStore
	forward *forward.Forwarder
	flash   *flashWindow
	tray    *application.SystemTray

	mu        sync.Mutex
	notify    bool   // the notification center allows the notifications of the app
	serving   string // why the server does not serve, "" when it does
	configErr string // why the config was not applied, "" when it was
}

func main() {
	addr := os.Getenv("CLIMENOLE_ADDR")
	if addr == "" {
		addr = server.DefaultAddr
	}
	a := &app{notes: notifications.New(), set: loadSettings(), texts: textsFor(systemLang()), addr: addr}
	a.forward = forward.New()
	a.forward.Start(context.Background())
	a.svc = service.New(a.forward.Wrap(&presenter{a: a}))
	a.svc.SetGoBack(goBack) // for go_back of the REST API, as from Raycast
	a.svc.SetMuted(a.set.Muted)
	a.todos = newTodoStore()
	a.svc.Restore(a.todos.load())
	a.notes.OnNotificationResponse(a.onNotificationClicked)
	a.svc.SetStallMessage(func(minutes int) string {
		if minutes == 1 {
			return a.texts.stalledMinute
		}
		return fmt.Sprintf(a.texts.stalled, minutes)
	})
	a.svc.SetSummary(func(n int) service.Notice {
		return service.Notice{Title: "climenole", Message: fmt.Sprintf(a.texts.quietSummary, n),
			Level: service.Info, Channels: []string{service.Banner, service.Sound}, Sound: "Glass"}
	})

	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		log.Fatal(err)
	}
	a.wails = application.New(application.Options{
		Name:        "climenole",
		Description: "the flapper of Claude",
		Services:    []application.Service{application.NewService(a.notes)},
		Assets:      application.AssetOptions{Handler: http.FileServerFS(sub)},
		Mac: application.MacOptions{
			// An item in the menu bar: no icon in the Dock.
			ActivationPolicy: application.ActivationPolicyAccessory,
		},
		RawMessageHandler: a.onMessage,
		LogLevel:          logLevel(),
	})
	a.banner = newBannerWindow(a.wails, a.texts)
	a.flash = newFlashWindow(a.wails)
	a.todo = newTodoWindow(a.wails, a.texts, a.svc, a.set.TodoOnTop)
	a.tray = a.wails.SystemTray.New()
	setTrayIcon(a.tray)
	a.tray.SetTooltip("climenole")
	a.updateMenu()
	a.svc.Watch(func(n *notify.Notification) {
		// A notification acknowledged or snoozed (by a hook, by Claude, by
		// the CLI) takes its banner away; one told again shows it again,
		// by the presenter.
		if n.Status == service.Acknowledged || n.SnoozedUntil != nil {
			a.banner.remove(n.ID)
		}
		if service.IsTodo(n.Level) {
			a.todos.save(a.svc.Todos(), time.Now())
			a.todo.render()
		}
		a.updateMenu()
	})
	a.svc.WatchQuiet(func(q *notify.Quiet) {
		var until time.Time
		if q.QuietUntil != nil {
			until, _ = time.Parse(time.RFC3339, *q.QuietUntil)
		}
		a.set.setQuiet(until)
		a.updateMenu()
	})
	// A quiet that was going on when the app quit goes on.
	if until := a.set.QuietUntil; until.After(time.Now()) {
		a.svc.Quiet(until)
	}

	// macOS reopens the app when the user clicks its notification in the
	// notification center, and Wails then shows every hidden window: the
	// TODO window, the banner, the flash. The app has no Dock icon to
	// reopen it by, so the hook keeps them as they are.
	a.wails.Event.RegisterApplicationEventHook(events.Mac.ApplicationShouldHandleReopen, func(e *application.ApplicationEvent) {
		e.Cancel()
	})
	a.wails.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go a.allowNotifications()
		a.watchConfig()
		go a.serve()
	})
	if err := a.wails.Run(); err != nil {
		log.Fatal(err)
	}
}

// watchConfig applies the config of the user, now and each time it changes.
// A config that cannot be used is shown in the menu, and the one before
// stays.
func (a *app) watchConfig() {
	path, err := config.Path()
	if err != nil {
		log.Printf("config: %v", err)
		return
	}
	setErr := func(msg string) {
		a.mu.Lock()
		changed := a.configErr != msg
		a.configErr = msg
		a.mu.Unlock()
		if changed {
			a.updateMenu()
		}
	}
	config.Watch(context.Background(), path, config.WatchInterval,
		func(c *config.Config) {
			a.svc.SetStyles(c.Styles(service.DefaultStyles()))
			a.svc.SetQuietTurn(c.QuietTurn())
			a.svc.SetStallAfter(c.StallAfter())
			a.banner.seconds.Store(int64(c.BannerSeconds()))
			a.banner.which.Store(c.BannerScreen())
			a.forward.SetRule(c.ForwardRule())
			setErr("")
		},
		func(err error) {
			log.Printf("config not applied; the one before stays: %v", err)
			setErr(err.Error())
		})
}

// serve serves the MCP tools and the REST API until the app quits.
func (a *app) serve() {
	l, err := server.Listen(a.addr)
	if err != nil {
		a.mu.Lock()
		a.serving = err.Error()
		a.mu.Unlock()
		log.Printf("listen: %v", err)
		a.updateMenu()
		return
	}
	log.Printf("climenole serves http://%s/mcp", a.addr)
	if err := server.Serve(context.Background(), l, server.New(a.svc, a.addr)); err != nil {
		log.Printf("serve: %v", err)
	}
}

// allowNotifications asks the system for the notifications, once. Without a
// bundle (go run, a plain binary) there are none, and the banner tells them.
func (a *app) allowNotifications() {
	ok, err := a.notes.RequestNotificationAuthorization()
	if err != nil {
		log.Printf("notifications: %v", err)
	}
	a.mu.Lock()
	a.notify = ok && err == nil
	a.mu.Unlock()
}

// notifyAllowed tells whether the notification center takes the
// notifications of the app; until it does, it asks again each time, so that
// a permission given in the System Settings later is seen.
func (a *app) notifyAllowed() bool {
	a.mu.Lock()
	ok := a.notify
	a.mu.Unlock()
	if ok {
		return true
	}
	ok, err := a.notes.CheckNotificationAuthorization()
	ok = ok && err == nil
	a.mu.Lock()
	a.notify = ok
	a.mu.Unlock()
	return ok
}

// onMessage takes the messages of the pages.
func (a *app) onMessage(w application.Window, msg string, _ *application.OriginInfo) {
	if os.Getenv("CLIMENOLE_DEBUG") != "" {
		log.Printf("message from %s: %s", w.Name(), msg)
	}
	switch {
	case strings.HasPrefix(msg, "climenole:size:"):
		var height int
		fmt.Sscan(strings.TrimPrefix(msg, "climenole:size:"), &height)
		a.banner.resize(height)
	case strings.HasPrefix(msg, "climenole:open:"):
		var id int64
		if _, err := fmt.Sscan(strings.TrimPrefix(msg, "climenole:open:"), &id); err == nil {
			go a.open(id)
		}
	case strings.HasPrefix(msg, "climenole:todo:done:"):
		var id int64
		if _, err := fmt.Sscan(strings.TrimPrefix(msg, "climenole:todo:done:"), &id); err == nil {
			go a.svc.Ack(context.Background(), &notify.AckPayload{ID: &id})
		}
	case strings.HasPrefix(msg, "climenole:todo:go:"):
		var id int64
		if _, err := fmt.Sscan(strings.TrimPrefix(msg, "climenole:todo:go:"), &id); err == nil {
			go goBack(a.svc.Origin(id))
		}
	case msg == "climenole:todo:ontop:on", msg == "climenole:todo:ontop:off":
		on := msg == "climenole:todo:ontop:on"
		a.todo.setOnTop(on)
		a.set.setTodoOnTop(on)
	case strings.HasPrefix(msg, "climenole:ack:"):
		var id int64
		if _, err := fmt.Sscan(strings.TrimPrefix(msg, "climenole:ack:"), &id); err == nil {
			go a.svc.Ack(context.Background(), &notify.AckPayload{ID: &id})
		}
	case strings.HasPrefix(msg, "climenole:snooze:"):
		var id int64
		var minutes int
		if _, err := fmt.Sscanf(strings.TrimPrefix(msg, "climenole:snooze:"), "%d:%d", &id, &minutes); err == nil {
			go a.svc.Snooze(context.Background(), &notify.SnoozePayload{ID: id, Minutes: minutes})
		}
	}
}

// open acknowledges the notification id, which the user clicked, and goes
// back to the app and the terminal it came from, when they are known.
func (a *app) open(id int64) {
	a.svc.Ack(context.Background(), &notify.AckPayload{ID: &id})
	goBack(a.svc.Origin(id))
}

// activate brings the app of the bundle identifier to the front, by open.
// The identifier is an argument, never a part of a command line. Only on
// macOS, where the hooks tell the app.
func activate(bundleID string) {
	if runtime.GOOS != "darwin" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "open", "-b", bundleID).CombinedOutput(); err != nil {
		log.Printf("open %s: %v: %s", bundleID, err, out)
	}
}

// onNotificationClicked opens the notification of the notification center
// the user clicked.
func (a *app) onNotificationClicked(r notifications.NotificationResult) {
	if r.Error != nil {
		log.Printf("notification response: %v", r.Error)
		return
	}
	if r.Response.ActionIdentifier != notifications.DefaultActionIdentifier {
		return
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(r.Response.ID, "climenole-"), 10, 64)
	if err != nil || !strings.HasPrefix(r.Response.ID, "climenole-") {
		return
	}
	a.open(id)
}

// updateMenu makes the menu of the item in the menu bar again, with the
// latest notifications.
func (a *app) updateMenu() {
	tx := a.texts
	m := a.wails.NewMenu()

	a.mu.Lock()
	serving := a.serving
	a.mu.Unlock()
	if serving != "" {
		m.Add(tx.notServing + ": " + serving).SetEnabled(false)
	} else {
		m.Add(fmt.Sprintf(tx.serving, a.addr)).SetEnabled(false)
	}
	a.mu.Lock()
	configErr := a.configErr
	a.mu.Unlock()
	if configErr != "" {
		// The first line only: the whole of it is in the log.
		line, _, _ := strings.Cut(configErr, "\n")
		if r := []rune(line); len(r) > 80 {
			line = string(r[:79]) + "…"
		}
		m.Add("⚠ " + tx.configError + ": " + line).SetEnabled(false)
	}
	m.AddSeparator()

	m.Add(fmt.Sprintf(tx.todoMenu, openTodos(a.svc.Todos()))).OnClick(func(*application.Context) {
		a.todo.show()
	})
	m.AddSeparator()

	list, _ := a.svc.List(context.Background(), &notify.ListPayload{Limit: recentItems})
	if len(list.Notifications) == 0 {
		m.Add(tx.noNotifications).SetEnabled(false)
	}
	for _, n := range list.Notifications {
		n := n
		m.Add(menuLabel(n)).OnClick(func(*application.Context) { a.banner.push(n, false) })
	}
	if len(list.Notifications) > 0 {
		m.Add(tx.clearBanners).OnClick(func(*application.Context) { a.banner.clear() })
	}
	m.AddSeparator()

	if until := a.svc.QuietUntil(); !until.IsZero() {
		m.Add(fmt.Sprintf(tx.quietNow, until.Local().Format("15:04"))).SetEnabled(false)
	}
	mute := m.AddCheckbox(tx.mute, a.svc.Muted())
	mute.OnClick(func(*application.Context) {
		on := mute.Checked()
		a.svc.SetMuted(on)
		a.set.setMuted(on)
		a.updateTray()
	})
	quiet := m.AddSubmenu(tx.quiet)
	for _, q := range []struct {
		label string
		d     time.Duration
	}{{tx.minutes30, 30 * time.Minute}, {tx.hour1, time.Hour}, {tx.hours2, 2 * time.Hour}} {
		quiet.Add(q.label).OnClick(func(*application.Context) { a.svc.Quiet(time.Now().Add(q.d)) })
	}
	quiet.Add(tx.quietMorning).OnClick(func(*application.Context) { a.svc.Quiet(nextMorning(time.Now())) })
	if !a.svc.QuietUntil().IsZero() {
		quiet.AddSeparator()
		quiet.Add(tx.quietEnd).OnClick(func(*application.Context) { a.svc.Quiet(time.Time{}) })
	}
	test := m.AddSubmenu(tx.test)
	for _, level := range []string{service.Info, service.Success, service.Warning, service.Error, service.Attention} {
		level := level
		test.Add(level).OnClick(func(*application.Context) {
			go a.svc.Send(context.Background(), &notify.SendPayload{Message: tx.testMessage, Level: level, Source: ptr("climenole")})
		})
	}
	m.Add(tx.copyMCP).OnClick(func(*application.Context) {
		a.wails.Clipboard.SetText("claude mcp add --transport http --scope user climenole http://" + a.addr + "/mcp")
	})
	atLogin := m.AddCheckbox(tx.atLogin, false)
	if on, err := a.wails.Autostart.IsEnabled(); err == nil {
		atLogin.SetChecked(on)
	}
	atLogin.OnClick(func(*application.Context) {
		var err error
		if atLogin.Checked() {
			err = a.wails.Autostart.Enable()
		} else {
			err = a.wails.Autostart.Disable()
		}
		if err != nil {
			log.Printf("start at login: %v", err)
		}
	})
	m.AddSeparator()
	m.Add(tx.quit).OnClick(func(*application.Context) { a.wails.Quit() })
	a.tray.SetMenu(m)
	a.updateTray()
}

// updateTray shows in the menu bar whether the notifications are muted or
// quiet, and how many TODOs are open.
func (a *app) updateTray() {
	label, tip := "", "climenole"
	switch until := a.svc.QuietUntil(); {
	case a.svc.Muted():
		label, tip = "×", "climenole: "+a.texts.muted
	case !until.IsZero():
		label, tip = "z", "climenole: "+fmt.Sprintf(a.texts.quietNow, until.Local().Format("15:04"))
	}
	if n := openTodos(a.svc.Todos()); n > 0 {
		label = strings.TrimSpace(label + " " + strconv.Itoa(n))
		tip += "\n" + fmt.Sprintf(a.texts.todoMenu, n)
	}
	a.tray.SetLabel(label)
	a.tray.SetTooltip(tip)
}

// openTodos is how many of todos are open.
func openTodos(todos []*notify.Notification) int {
	n := 0
	for _, t := range todos {
		if t.Status == service.Open {
			n++
		}
	}
	return n
}

// menuLabel is the item of the menu of n.
func menuLabel(n *notify.Notification) string {
	at := n.At
	if t, err := time.Parse(time.RFC3339, n.At); err == nil {
		at = t.Local().Format("15:04")
	}
	what := n.Message
	if n.Todo != nil {
		what = *n.Todo
	}
	text := n.Title + " — " + what
	if n.Source != nil && *n.Source != "" {
		where := *n.Source
		if n.Branch != nil {
			where += " · " + *n.Branch
		}
		text = "[" + where + "] " + text
	}
	if r := []rune(text); len(r) > 60 {
		text = string(r[:59]) + "…"
	}
	if n.Muted {
		text += " (muted)"
	}
	mark := "●" // open
	switch {
	case n.Status == service.Acknowledged:
		mark = "✓"
	case n.SnoozedUntil != nil:
		mark = "z"
	case n.RepeatUntil != nil:
		mark = "↻"
	}
	return mark + " " + at + "  " + text
}

// nextMorning is the next 9:00 after t, in its location.
func nextMorning(t time.Time) time.Time {
	m := time.Date(t.Year(), t.Month(), t.Day(), 9, 0, 0, 0, t.Location())
	if !m.After(t) {
		m = m.AddDate(0, 0, 1)
	}
	return m
}

// logLevel is debug with CLIMENOLE_DEBUG, for the log of Wails.
func logLevel() slog.Level {
	if os.Getenv("CLIMENOLE_DEBUG") != "" {
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

func ptr[T any](v T) *T { return &v }
