package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	notify "github.com/ikawaha/climenole/gen/notify"
	"github.com/ikawaha/climenole/internal/config"
	"github.com/ikawaha/climenole/internal/service"
)

// keepDone is how long a TODO done stays in the list, and in the file.
const keepDone = 3 * 24 * time.Hour

// todoStore keeps the TODOs between the runs of the app, in todos.json
// beside state.json (config.TodosPath).
type todoStore struct {
	path string
	mu   sync.Mutex
}

func newTodoStore() *todoStore {
	path, err := config.TodosPath()
	if err != nil {
		log.Printf("todos: %v", err)
	}
	return &todoStore{path: path}
}

// load reads the TODOs saved; none when there is no file.
func (t *todoStore) load() []*notify.Notification {
	if t.path == "" {
		return nil
	}
	b, err := os.ReadFile(t.path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("todos: %v", err)
		}
		return nil
	}
	var saved []savedTodo
	if err := json.Unmarshal(b, &saved); err != nil {
		log.Printf("todos: %s: %v", t.path, err)
		return nil
	}
	list := make([]*notify.Notification, 0, len(saved))
	for _, s := range saved {
		list = append(list, &notify.Notification{
			ID: s.ID, At: s.At, Title: s.Title, Todo: s.Todo, Message: s.Message, Level: s.Level,
			Source: s.Source, Branch: s.Branch, Terminal: s.Terminal, App: s.App, Status: s.Status, AcknowledgedAt: s.AcknowledgedAt, Channels: []string{},
		})
	}
	return list
}

// savedTodo is a TODO in todos.json: what is kept of a notification, in
// names of its own, so that the file does not change with the generated
// code.
type savedTodo struct {
	ID             int64   `json:"id"`
	At             string  `json:"at"`
	Title          string  `json:"title"`
	Todo           *string `json:"todo,omitempty"`
	Message        string  `json:"message"`
	Level          string  `json:"level"`
	Source         *string `json:"source,omitempty"`
	Branch         *string `json:"branch,omitempty"`
	Terminal       *string `json:"terminal,omitempty"`
	App            *string `json:"app,omitempty"`
	Status         string  `json:"status"`
	AcknowledgedAt *string `json:"acknowledged_at,omitempty"`
}

// save writes the TODOs to keep: the open ones, and those done within
// keepDone.
func (t *todoStore) save(todos []*notify.Notification, now time.Time) {
	if t.path == "" {
		return
	}
	saved := []savedTodo{}
	for _, n := range kept(todos, now) {
		saved = append(saved, savedTodo{
			ID: n.ID, At: n.At, Title: n.Title, Todo: n.Todo, Message: n.Message, Level: n.Level,
			Source: n.Source, Branch: n.Branch, Terminal: n.Terminal, App: n.App, Status: n.Status, AcknowledgedAt: n.AcknowledgedAt,
		})
	}
	b, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(t.path), 0o700); err != nil {
		log.Printf("todos: %v", err)
		return
	}
	// The TODOs hold what Claude wrote: for the user alone. Written whole
	// or not at all.
	tmp := t.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		log.Printf("todos: %v", err)
		return
	}
	if err := os.Rename(tmp, t.path); err != nil {
		log.Printf("todos: %v", err)
	}
}

// kept are the TODOs of todos to keep at now: the open ones, and those
// done within keepDone.
func kept(todos []*notify.Notification, now time.Time) []*notify.Notification {
	return slices.DeleteFunc(slices.Clone(todos), func(n *notify.Notification) bool {
		if n.Status == service.Open || n.AcknowledgedAt == nil {
			return false
		}
		at, err := time.Parse(time.RFC3339, *n.AcknowledgedAt)
		return err == nil && now.Sub(at) > keepDone
	})
}

// todoWindow is the window of the TODOs: the open ones with a box to check
// them off, and those done below. Closing it hides it.
type todoWindow struct {
	win *application.WebviewWindow
	tx  texts
	svc *service.Service
	mu  sync.Mutex
	// onTop is whether the window keeps on top of the others.
	onTop bool
}

func newTodoWindow(w *application.App, tx texts, svc *service.Service, onTop bool) *todoWindow {
	win := w.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:        "todo",
		Title:       tx.todoTitle,
		URL:         "/todo.html",
		Width:       420,
		Height:      540,
		MinWidth:    320,
		MinHeight:   240,
		Hidden:      true,
		AlwaysOnTop: onTop,
		Mac: application.MacWindow{
			// Shown on the Space the user is on, also over a full-screen app.
			CollectionBehavior: application.MacWindowCollectionBehaviorMoveToActiveSpace | application.MacWindowCollectionBehaviorFullScreenAuxiliary,
		},
	})
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		win.Hide()
		e.Cancel()
	})
	return &todoWindow{win: win, tx: tx, svc: svc, onTop: onTop}
}

// todoItem is what todo.html shows of a TODO.
type todoItem struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Todo    string `json:"todo,omitempty"`
	Message string `json:"message"`
	Level   string `json:"level"`
	Source  string `json:"source,omitempty"`
	Branch  string `json:"branch,omitempty"`
	Time    string `json:"time"`
	App     bool   `json:"app"`
}

// todoView is what todo.html shows.
type todoView struct {
	Sessions []sessionItem `json:"sessions"`
	Open     []todoItem    `json:"open"`
	Done     []todoItem    `json:"done"`
	OnTop    bool          `json:"on_top"`
	Texts    todoTexts     `json:"texts"`
}

// sessionItem is a session of Claude in the window: its state, since when,
// and what it waits for.
type sessionItem struct {
	Source  string `json:"source"`
	Branch  string `json:"branch,omitempty"`
	State   string `json:"state"`
	Since   string `json:"since"` // RFC 3339, for how long, counted in the page
	Time    string `json:"time"`  // the clock time of Since
	Todo    string `json:"todo,omitempty"`
	Message string `json:"message,omitempty"`
	Go      bool   `json:"go"`
}

type todoTexts struct {
	Title    string            `json:"title"`
	Empty    string            `json:"empty"`
	Done     string            `json:"done"`
	Check    string            `json:"check"`
	Go       string            `json:"go"`
	Sessions string            `json:"sessions"`
	States   map[string]string `json:"states"`
	JustNow  string            `json:"just_now"`
	Minute   string            `json:"minute"`
	Hour     string            `json:"hour"`
	OnTop    string            `json:"on_top"`
}

// viewOf is the view at now of the sessions, in their order, and of todos:
// the open ones the newest first, and the ones done within keepDone, the
// latest done first.
func viewOf(todos []*notify.Notification, sessions []service.Session, now time.Time, tx texts) todoView {
	v := todoView{Sessions: []sessionItem{}, Open: []todoItem{}, Done: []todoItem{}, Texts: todoTexts{
		Title: tx.todoTitle, Empty: tx.todoEmpty, Done: tx.todoDone, Check: tx.todoCheck, Go: tx.todoGo,
		Sessions: tx.sessions,
		States: map[string]string{
			service.Waiting: tx.waiting, service.Working: tx.working, service.Finished: tx.finished, service.Failed: tx.failed,
		},
		JustNow: tx.justNow, Minute: tx.minute, Hour: tx.hour, OnTop: tx.keepOnTop,
	}}
	for _, k := range sessions {
		v.Sessions = append(v.Sessions, sessionItem{
			Source: k.Source, Branch: k.Branch, State: k.State,
			Since: k.Since.Format(time.RFC3339), Time: shortTime(k.Since.Format(time.RFC3339), now),
			Todo: k.Todo, Message: k.Message, Go: k.App != "" || k.Terminal != "",
		})
	}
	var done []*notify.Notification
	for _, n := range slices.Backward(kept(todos, now)) {
		if n.Status != service.Open {
			done = append(done, n)
			continue
		}
		v.Open = append(v.Open, itemOf(n, n.At, now))
	}
	slices.SortStableFunc(done, func(a, b *notify.Notification) int {
		return strings.Compare(deref(b.AcknowledgedAt), deref(a.AcknowledgedAt))
	})
	for _, n := range done {
		v.Done = append(v.Done, itemOf(n, deref(n.AcknowledgedAt), now))
	}
	return v
}

func itemOf(n *notify.Notification, at string, now time.Time) todoItem {
	it := todoItem{ID: n.ID, Title: n.Title, Message: n.Message, Level: n.Level, App: n.App != nil, Time: shortTime(at, now)}
	if n.Source != nil {
		it.Source = *n.Source
	}
	if n.Todo != nil {
		it.Todo = *n.Todo
	}
	if n.Branch != nil {
		it.Branch = *n.Branch
	}
	return it
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// shortTime is the time of at: the hour today, with the day before.
func shortTime(at string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	t = t.In(now.Location())
	if y, m, d := t.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return t.Format("15:04")
	}
	return t.Format("1/2 15:04")
}

// render shows the sessions and the TODOs of the service in the window.
func (t *todoWindow) render() {
	v := viewOf(t.svc.Todos(), t.svc.Sessions(), time.Now(), t.tx)
	t.mu.Lock()
	v.OnTop = t.onTop
	t.mu.Unlock()
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	t.win.ExecJS("window.climenole.render(" + string(b) + ")")
}

// show brings the window to the front.
func (t *todoWindow) show() {
	t.render()
	t.win.Show()
	t.win.Focus()
}

// setOnTop keeps the window on top of the others, or not.
func (t *todoWindow) setOnTop(on bool) {
	t.mu.Lock()
	t.onTop = on
	t.mu.Unlock()
	t.win.SetAlwaysOnTop(on)
}
