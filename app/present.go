package main

import (
	"context"
	"encoding/json"
	"log"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	notify "github.com/ikawaha/climenole/gen/notify"
	"github.com/ikawaha/climenole/internal/config"
	"github.com/ikawaha/climenole/internal/present"
	"github.com/ikawaha/climenole/internal/service"
)

// bannerWidth is the width of the banners, with their margin.
const bannerWidth = 380

// flashFor is how long the flash window stays: the animation of flash.html
// and a little more.
const flashFor = 1800 * time.Millisecond

// levelColors are the colors of the flash of each level.
var levelColors = map[string]string{
	service.Info:      "#6b7f99",
	service.Success:   "#2e9e5b",
	service.Warning:   "#d99a00",
	service.Error:     "#d64541",
	service.Attention: "#3478f6",
}

// presenter tells notices with the app.
type presenter struct {
	a     *app
	voice present.Voice
}

var _ service.Presenter = (*presenter)(nil)

// Present tells n on its channels. A notification the notification center
// does not take is told by a banner instead.
func (p *presenter) Present(_ context.Context, n service.Notice) []string {
	var told []string
	channels := n.Channels
	if !overlays {
		// No banner nor flash on this desktop (Wayland): told by a
		// notification instead.
		if slices.ContainsFunc(channels, func(c string) bool { return c == service.Banner || c == service.Flash }) {
			channels = slices.DeleteFunc(slices.Clone(channels), func(c string) bool { return c == service.Banner || c == service.Flash })
			if !slices.Contains(channels, service.Notification) {
				channels = append(channels, service.Notification)
			}
		}
	} else if slices.Contains(channels, service.Notification) && !p.a.notifyAllowed() && !slices.Contains(channels, service.Banner) {
		channels = append(slices.Clone(channels), service.Banner)
	}
	for _, c := range channels {
		ok := false
		switch c {
		case service.Notification:
			ok = p.a.notifyAllowed() && p.notifyCenter(n)
		case service.Banner:
			p.a.banner.push(wireOf(n), n.Sticky())
			ok = true
		case service.Flash:
			p.a.flash.flash(levelColors[n.Level])
			ok = true
		case service.Sound:
			ok = p.voice.PlaySound(n.Sound)
		case service.Speech:
			ok = p.voice.Speak(present.SpeechOf(n))
		}
		if ok {
			told = append(told, c)
		}
	}
	return told
}

// notifyCenter shows n in the notification center, silent: the sound
// channel plays the sound.
func (p *presenter) notifyCenter(n service.Notice) bool {
	err := p.a.notes.SendNotification(notifications.NotificationOptions{
		ID:       "climenole-" + strconv.FormatInt(n.ID, 10),
		Title:    n.Title,
		Subtitle: n.Where(),
		Body:     n.Text(),
		Sound:    &notifications.NotificationSound{Silent: true},
	})
	if err != nil {
		log.Printf("notification: %v", err)
		return false
	}
	return true
}

// wireOf is the notification of n, as the service returns it.
func wireOf(n service.Notice) *notify.Notification {
	w := &notify.Notification{ID: n.ID, At: n.At.Format(time.RFC3339), Title: n.Title, Message: n.Message, Level: n.Level}
	if n.Source != "" {
		w.Source = &n.Source
	}
	if n.App != "" {
		w.App = &n.App
	}
	if n.Todo != "" {
		w.Todo = &n.Todo
	}
	if n.Branch != "" {
		w.Branch = &n.Branch
	}
	if n.Terminal != "" {
		w.Terminal = &n.Terminal
	}
	return w
}

// bannerWindow is the panel of the banners, at the top right of a screen:
// the one with the mouse pointer when a banner came, or the primary one, as
// banner.screen of the config says. It is as tall as its banners, and hidden
// when there are none.
type bannerWindow struct {
	win *application.WebviewWindow
	// seconds is how long a banner that is not sticky stays (banner.seconds
	// of the config).
	seconds atomic.Int64
	// which is banner.screen of the config: config.ScreenMouse or
	// config.ScreenPrimary.
	which atomic.Value
	// screen is the ID of the screen the panel is on, chosen when a banner
	// comes, so that the banners do not move as the pointer does.
	mu     sync.Mutex
	screen string
	// snooze are the buttons that snooze a banner, and ackLabel the tooltip
	// of the one that acknowledges it, in the language of the app.
	snooze    []snoozeButton
	ackLabel  string
	openLabel string
}

// snoozeButton is a button of a banner that snoozes it.
type snoozeButton struct {
	Label   string `json:"label"`
	Minutes int    `json:"minutes"`
}

func newBannerWindow(w *application.App, tx texts) *bannerWindow {
	b := &bannerWindow{
		win:       w.Window.NewWithOptions(overlayOptions("banner", "/banner.html", bannerWidth, 10, false)),
		snooze:    []snoozeButton{{tx.snooze5, 5}, {tx.snooze15, 15}},
		ackLabel:  tx.ack,
		openLabel: tx.open,
	}
	b.seconds.Store(config.DefaultBannerSeconds)
	b.which.Store(config.ScreenMouse)
	return b
}

// bannerData is what banner.html shows of a notification.
type bannerData struct {
	ID       int64          `json:"id"`
	Snooze   []snoozeButton `json:"snooze"`
	AckLabel string         `json:"ackLabel"`
	// OpenLabel is the tooltip of a banner whose click brings an app to
	// the front; "" for none.
	OpenLabel string `json:"openLabel,omitempty"`
	Title     string `json:"title"`
	Todo      string `json:"todo,omitempty"`
	Message   string `json:"message"`
	Level     string `json:"level"`
	Source    string `json:"source,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Time      string `json:"time"`
	Sticky    bool   `json:"sticky"`
	Seconds   int    `json:"seconds"`
}

// push shows a banner of n, which stays until clicked when sticky.
func (b *bannerWindow) push(n *notify.Notification, sticky bool) {
	// A banner of no notification (ID 0, such as the summary after a quiet)
	// has nothing to snooze nor acknowledge.
	snooze := b.snooze
	if n.ID == 0 {
		snooze = nil
	}
	d := bannerData{ID: n.ID, Snooze: snooze, AckLabel: b.ackLabel, Title: n.Title, Message: n.Message, Level: n.Level, Time: n.At, Sticky: sticky, Seconds: int(b.seconds.Load())}
	if t, err := time.Parse(time.RFC3339, n.At); err == nil {
		d.Time = t.Local().Format("15:04")
	}
	if n.Source != nil {
		d.Source = *n.Source
	}
	if n.Todo != nil {
		d.Todo = *n.Todo
	}
	if n.Branch != nil {
		d.Branch = *n.Branch
	}
	if n.App != nil && n.ID != 0 {
		d.OpenLabel = b.openLabel
	}
	js, err := json.Marshal(d)
	if err != nil {
		return
	}
	// The banners go where the user is now; those shown already go along.
	s := bannerScreen(b.which.Load().(string))
	b.mu.Lock()
	b.screen = s.ID
	b.mu.Unlock()
	// The page tells its height (climenole:size), on which the panel is
	// shown or hidden.
	b.win.ExecJS("window.climenole.push(" + string(js) + ")")
}

func (b *bannerWindow) clear() { b.win.ExecJS("window.climenole.clear()") }

// remove takes the banner of id away.
func (b *bannerWindow) remove(id int64) {
	b.win.ExecJS("window.climenole.remove(" + strconv.FormatInt(id, 10) + ")")
}

// resize makes the panel as tall as its banners, at the top right of the
// work area of its screen, and hides it with none.
func (b *bannerWindow) resize(height int) {
	if height <= 0 {
		b.win.Hide()
		return
	}
	b.mu.Lock()
	id := b.screen
	b.mu.Unlock()
	area := screenByID(screens(), id).WorkArea
	height = min(height, area.Height)
	place(b.win, application.Rect{X: area.X + area.Width - bannerWidth, Y: area.Y, Width: bannerWidth, Height: height})
	// Shown each time, also when it is visible already: after the user
	// moved to another Space or into a full-screen app, it may be behind.
	// The panel does not activate the app, so this takes no focus.
	b.win.Show()
}

// flashWindow makes the edges of every screen glow for a moment, with a
// panel on each screen through which the clicks go.
type flashWindow struct {
	app *application.App

	mu     sync.Mutex
	panels map[string]*application.WebviewWindow // by the ID of the screen
	timer  *time.Timer
}

func newFlashWindow(w *application.App) *flashWindow {
	return &flashWindow{app: w, panels: map[string]*application.WebviewWindow{}}
}

// flash makes the edges of every screen glow in color.
func (f *flashWindow) flash(color string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	js := "window.climenole.flash(" + strconv.Quote(color) + ")"
	for _, s := range screens() {
		p, ok := f.panels[s.ID]
		if !ok {
			// A panel is made the first time its screen glows, and kept: a
			// display taken away and put back gets its panel again.
			p = f.app.Window.NewWithOptions(overlayOptions("flash-"+s.ID, "/flash.html", 10, 10, true))
			f.panels[s.ID] = p
		}
		place(p, flashArea(s))
		p.ExecJS(js)
		p.Show()
	}
	if f.timer != nil {
		f.timer.Stop()
	}
	f.timer = time.AfterFunc(flashFor, f.hide)
}

// hide hides the panels of every screen, also of those taken away.
func (f *flashWindow) hide() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.panels {
		p.Hide()
	}
}

// place puts win at r, in the points of Wails (Y down from the top of the
// primary screen). SetBounds of Wails v3.1.0 on macOS places the window with
// the size it had and then resizes it keeping its bottom left corner, which
// leaves a window that grows sticking out above r (the flash panel of a
// screen made 10 points tall, the first time). The size goes first here, so
// that the position is computed with it.
func place(win *application.WebviewWindow, r application.Rect) {
	win.SetSize(r.Width, r.Height)
	win.SetPosition(r.X, r.Y)
}

// overlayOptions are the options of a panel above the other windows, also
// those in full screen and on every Space, that does not take the focus nor
// activate the app; clickThrough lets the clicks go through it.
func overlayOptions(name, url string, width, height int, clickThrough bool) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name:              name,
		URL:               url,
		Width:             width,
		Height:            height,
		Frameless:         true,
		Hidden:            true,
		AlwaysOnTop:       true,
		DisableResize:     true,
		IgnoreMouseEvents: clickThrough,
		// Windows: not on the taskbar nor in Alt+Tab.
		Windows:                    application.WindowsWindow{HiddenOnTaskbar: true},
		BackgroundType:             application.BackgroundTypeTransparent,
		BackgroundColour:           application.NewRGBA(0, 0, 0, 0),
		DefaultContextMenuDisabled: true,
		Mac: application.MacWindow{
			Backdrop:           application.MacBackdropTransparent,
			DisableShadow:      true,
			WindowLevel:        application.MacWindowLevelStatus,
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces | application.MacWindowCollectionBehaviorFullScreenAuxiliary,
			WindowClass:        application.MacWindowClassPanel,
			PanelPreferences:   application.MacPanelPreferences{NonActivating: true, BecomesKeyOnlyIfNeeded: true},
		},
	}
}
