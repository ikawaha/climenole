// Package service implements the notify service: it keeps the history of the
// notifications, chooses how each is told from its level, and hands it to a
// Presenter, which tells it on this Mac.
package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	notify "github.com/ikawaha/climenole/gen/notify"
)

// The channels a notification can be told on.
const (
	Notification = "notification"
	Banner       = "banner"
	Flash        = "flash"
	Sound        = "sound"
	Speech       = "speech"
)

// The levels of a notification.
const (
	Info      = "info"
	Success   = "success"
	Warning   = "warning"
	Error     = "error"
	Attention = "attention"
)

// MaxHistory is how many notifications the history keeps.
const MaxHistory = 200

// MaxRepeats is how many notifications may repeat at a time.
const MaxRepeats = 3

// dedupWindow is how long a notification with the same source, title and
// message as the one before is not told again: a hook and the notify tool
// may tell the same thing at once.
const dedupWindow = 3 * time.Second

// Notice is a notification to tell, with how to tell it.
type Notice struct {
	ID       int64
	At       time.Time
	Title    string
	Message  string
	Level    string
	Source   string
	Channels []string
	Sound    string // a sound of the system, for the sound channel
	// Branch is the git branch of the session it came from; "" when not
	// known.
	Branch string
	// Terminal is where the session runs in its terminal app (herdr:<id>
	// or tty:<device>), to go back to it on a click; "" when not known.
	Terminal string
	// Session is the ID of the session of Claude Code it came from, as the
	// hooks tell; "" when not known, as for what Claude sends by the tool.
	Session string
	// Todo is what Claude wants the user to do; "" when it did not say.
	Todo string
	// App is the bundle identifier of the app the notification came from,
	// brought to the front when the user clicks it; "" when not known.
	App string
}

// Where is where the notice came from: the source, with the branch of
// its session when it is known.
func (n Notice) Where() string {
	if n.Source != "" && n.Branch != "" {
		return n.Source + " · " + n.Branch
	}
	return n.Source
}

// Text is what a notification center shows of the notice: what to do
// first, when it is said, then what happened.
func (n Notice) Text() string {
	if n.Todo != "" {
		return n.Todo + "\n" + n.Message
	}
	return n.Message
}

// Sticky tells whether a banner of the notice stays until clicked.
func (n Notice) Sticky() bool { return n.Level == Error || n.Level == Attention }

// Presenter tells notices to the user.
type Presenter interface {
	// Present tells n on its channels, without waiting for a sound or a voice
	// to end, and returns the channels it told it on.
	Present(ctx context.Context, n Notice) []string
}

// Style is how a level is told when the notification does not say.
type Style struct {
	Title    string
	Channels []string
	Sound    string
}

// DefaultStyles are the styles of the levels.
func DefaultStyles() map[string]Style {
	return map[string]Style{
		Info:      {Title: "Claude", Channels: []string{Notification}},
		Success:   {Title: "Done", Channels: []string{Notification, Sound}, Sound: "Glass"},
		Warning:   {Title: "Heads up", Channels: []string{Banner, Sound}, Sound: "Funk"},
		Error:     {Title: "Failed", Channels: []string{Banner, Sound, Flash}, Sound: "Basso"},
		Attention: {Title: "Waiting for you", Channels: []string{Banner, Sound, Flash}, Sound: "Ping"},
	}
}

// Service implements notify.Service.
type Service struct {
	presenter Presenter
	styles    map[string]Style
	now       func() time.Time

	// after starts a timer; time.AfterFunc but in tests.
	after func(time.Duration, func()) Timer

	mu    sync.Mutex
	muted bool
	// quietUntil is until when the notifications are quiet (zero for not),
	// quietTimer ends it, and missed are the IDs of the notifications not
	// told meanwhile, summed up when it ends.
	quietUntil time.Time
	quietTimer Timer
	missed     []int64
	// summary is the notice that sums up n notifications missed while it
	// was quiet; the app gives it in its language.
	summary       func(n int) Notice
	quietWatchers []func(*notify.Quiet)
	nextID        int64
	history       []*entry // the oldest first
	last          Notice
	watchers      []func(*notify.Notification)
	// sessions are the app, the branch and the terminal of each session,
	// as the hooks told last, for the notifications of the session that do
	// not tell, and its state.
	sessions        map[sessionKey]session
	sessionWatchers []func()
	// quietTurn is how short a turn is not told to have finished; 0 for
	// every turn told.
	quietTurn time.Duration
	// goBack goes back to the app and the terminal of a session; nil
	// without the app (SetGoBack).
	goBack func(app, terminal string)
	// stallAfter is how long a working session in which nothing moves is
	// taken to have stalled (0 for never), stallTimers tell when, and
	// stallMessage is the message that tells it.
	stallAfter   time.Duration
	stallTimers  map[sessionKey]Timer
	stallMessage func(minutes int) string
}

// session is what the hooks tell of the session of a source, and its
// state (sessions.go).
type session struct {
	app, branch, terminal string
	state                 string
	since, updated        time.Time
	todo, message         string
	// turn is when the user last answered in the session, and told when
	// it was last told of something more than info: once a turn is enough.
	turn, told time.Time
	// active is when it last moved: a notification, an answer, a tool
	// that started or ended. tools is how many of its tools run, and pre
	// whether the hooks tell when they start (PreToolUse).
	active time.Time
	tools  int
	pre    bool
}

// maxSessions is how many sessions sessions keeps; it is emptied past that.
const maxSessions = 100

// The statuses of a notification.
const (
	Open         = "open"
	Acknowledged = "acknowledged"
)

// Timer is a timer that can be stopped, as *time.Timer.
type Timer interface{ Stop() bool }

// entry is a notification in the history: the notice, what is told of it,
// and the timer that tells it again after a snooze.
type entry struct {
	notice Notice
	wire   *notify.Notification
	timer  Timer
	// every and until are the repeat of the notification: it is told again
	// every every while it is open, until until. Zero for none.
	every time.Duration
	until time.Time
}

// repeating tells whether e is told again by its repeat at t.
func (e *entry) repeating(t time.Time) bool {
	return e.every > 0 && e.wire.Status == Open && !t.After(e.until)
}

var _ notify.Service = (*Service)(nil)

// New returns a service that tells the notifications with p.
func New(p Presenter) *Service {
	return &Service{
		presenter: p, styles: DefaultStyles(), now: time.Now, nextID: 1, sessions: map[sessionKey]session{},
		quietTurn:  DefaultQuietTurn,
		stallAfter: DefaultStallAfter, stallTimers: map[sessionKey]Timer{},
		stallMessage: func(minutes int) string {
			if minutes == 1 {
				return "Claude has not moved for a minute"
			}
			return fmt.Sprintf("Claude has not moved for %d minutes", minutes)
		},
		after: func(d time.Duration, f func()) Timer { return time.AfterFunc(d, f) },
		summary: func(n int) Notice {
			return Notice{Title: "climenole", Message: fmt.Sprintf("%d notifications came while it was quiet", n),
				Level: Info, Channels: []string{Banner}}
		},
	}
}

// SetMuted mutes or unmutes the notifications: muted ones are kept in the
// history but not told.
func (s *Service) SetMuted(muted bool) {
	s.mu.Lock()
	s.muted = muted
	s.mu.Unlock()
}

// Muted tells whether the notifications are muted (until unmuted, not
// quiet).
func (s *Service) Muted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.muted
}

// SetSummary sets the notice that sums up the n notifications missed while
// it was quiet.
func (s *Service) SetSummary(f func(n int) Notice) {
	s.mu.Lock()
	s.summary = f
	s.mu.Unlock()
}

// WatchQuiet calls f each time the notifications become quiet or stop being.
func (s *Service) WatchQuiet(f func(*notify.Quiet)) {
	s.mu.Lock()
	s.quietWatchers = append(s.quietWatchers, f)
	s.mu.Unlock()
}

// quietLocked tells whether the notifications are quiet at t; call it with
// s.mu held.
func (s *Service) quietLocked(t time.Time) bool {
	return !s.quietUntil.IsZero() && t.Before(s.quietUntil)
}

// quietLockedState is the state of quiet; call it with s.mu held.
func (s *Service) quietLockedState() *notify.Quiet {
	q := &notify.Quiet{Muted: s.muted}
	if s.quietLocked(s.now()) {
		u := s.quietUntil.Format(time.RFC3339)
		q.QuietUntil = &u
	}
	return q
}

// Quiet makes the notifications quiet until until, or ends it with the zero
// time. A quiet that was going on is replaced.
func (s *Service) Quiet(until time.Time) {
	s.mu.Lock()
	if s.quietTimer != nil {
		s.quietTimer.Stop()
		s.quietTimer = nil
	}
	if until.IsZero() || !until.After(s.now()) {
		s.mu.Unlock()
		s.endQuiet()
		return
	}
	s.quietUntil = until
	s.quietTimer = s.after(until.Sub(s.now()), s.endQuiet)
	q := s.quietLockedState()
	watchers := slices.Clone(s.quietWatchers)
	s.mu.Unlock()
	for _, f := range watchers {
		f(q)
	}
}

// QuietUntil is until when the notifications are quiet; zero for not.
func (s *Service) QuietUntil() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.quietLocked(s.now()) {
		return time.Time{}
	}
	return s.quietUntil
}

// endQuiet ends the quiet, and sums up in one notice the notifications
// missed meanwhile that are still open.
func (s *Service) endQuiet() {
	s.mu.Lock()
	was := !s.quietUntil.IsZero()
	s.quietUntil = time.Time{}
	s.quietTimer = nil
	open := 0
	for _, id := range s.missed {
		if e := s.find(id); e != nil && e.wire.Status == Open {
			open++
		}
	}
	s.missed = nil
	summary, muted := s.summary, s.muted
	q := s.quietLockedState()
	watchers := slices.Clone(s.quietWatchers)
	s.mu.Unlock()
	if !was {
		return
	}
	if open > 0 && !muted && summary != nil {
		n := summary(open)
		n.At = s.now()
		s.presenter.Present(context.Background(), n)
	}
	for _, f := range watchers {
		f(q)
	}
}

// SetQuiet makes the notifications quiet for p.Minutes, or ends it with 0.
func (s *Service) SetQuiet(_ context.Context, p *notify.SetQuietPayload) (*notify.Quiet, error) {
	var until time.Time
	if p.Minutes > 0 {
		until = s.now().Add(time.Duration(p.Minutes) * time.Minute)
	}
	s.Quiet(until)
	return s.GetQuiet(context.Background())
}

// GetQuiet tells whether the notifications are muted or quiet now.
func (s *Service) GetQuiet(context.Context) (*notify.Quiet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.quietLockedState(), nil
}

// SetStyles replaces the styles of the levels, such as those of the
// config of the user. A level it leaves out keeps its style.
func (s *Service) SetStyles(styles map[string]Style) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[string]Style, len(s.styles))
	for name, st := range s.styles {
		next[name] = st
	}
	for name, st := range styles {
		next[name] = st
	}
	s.styles = next
}

// SetQuietTurn sets how short a turn is not told to have finished; 0 tells
// every turn.
func (s *Service) SetQuietTurn(d time.Duration) {
	s.mu.Lock()
	s.quietTurn = d
	s.mu.Unlock()
}

// Styles are the styles of the levels in use.
func (s *Service) Styles() map[string]Style {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.styles
}

// Watch calls f with a copy of each notification sent, acknowledged,
// snoozed or told again, after the change.
func (s *Service) Watch(f func(*notify.Notification)) {
	s.mu.Lock()
	s.watchers = append(s.watchers, f)
	s.mu.Unlock()
}

// Send tells the user the notification of p.
func (s *Service) Send(ctx context.Context, p *notify.SendPayload) (*notify.Notification, error) {
	return s.send(ctx, p, true)
}

// send tells the notification of p; with track, it is news of its session,
// which may change its state.
func (s *Service) send(ctx context.Context, p *notify.SendPayload, track bool) (*notify.Notification, error) {
	n, key := s.noticeOf(p)
	// What the session told already, or the end of a turn so short that
	// the user is likely still looking: kept in the history, but not told,
	// and not a TODO of its own.
	again := false
	if track {
		again = s.again(key, n) || s.quick(key, n)
		s.track(key, n)
	}
	var every, span time.Duration
	if r := p.Repeat; r != nil {
		every, span = time.Duration(r.EveryMinutes)*time.Minute, time.Duration(r.ForMinutes)*time.Minute
		if span < every {
			return nil, notify.MakeBadRequest(fmt.Errorf("repeat: for_minutes (%d) is shorter than every_minutes (%d)", r.ForMinutes, r.EveryMinutes))
		}
		s.mu.Lock()
		active := 0
		for _, e := range s.history {
			if e.repeating(n.At) {
				active++
			}
		}
		s.mu.Unlock()
		if active >= MaxRepeats {
			return nil, notify.MakeBadRequest(fmt.Errorf("repeat: %d notifications repeat already, the most at a time; acknowledge one first", active))
		}
	}

	s.mu.Lock()
	quiet := s.quietLocked(n.At)
	muted := s.muted || quiet
	var quietUntil *string
	if quiet {
		u := s.quietUntil.Format(time.RFC3339)
		quietUntil = &u
	}
	// The same of two sessions of the same source is no double, unless
	// one of them is not known (Claude told by the tool what a hook tells).
	dup := s.last.Message == n.Message && s.last.Title == n.Title && s.last.Source == n.Source &&
		(s.last.Session == n.Session || s.last.Session == "" || n.Session == "") &&
		n.At.Sub(s.last.At) < dedupWindow
	n.ID = s.nextID
	s.nextID++
	if !dup {
		s.last = n
	}
	s.mu.Unlock()

	told := []string{}
	if !muted && !dup && !again {
		if c := s.presenter.Present(ctx, n); c != nil {
			told = c
		}
	}
	res := &notify.Notification{
		ID:         n.ID,
		At:         n.At.Format(time.RFC3339),
		Title:      n.Title,
		Message:    n.Message,
		Level:      n.Level,
		Channels:   told,
		Muted:      muted,
		QuietUntil: quietUntil,
		Status:     Open,
	}
	if again {
		at := n.At.Format(time.RFC3339)
		res.Status, res.AcknowledgedAt = Acknowledged, &at
	}
	if n.Source != "" {
		res.Source = &n.Source
	}
	if n.App != "" {
		res.App = &n.App
	}
	if n.Todo != "" {
		res.Todo = &n.Todo
	}
	if n.Branch != "" {
		res.Branch = &n.Branch
	}
	if n.Terminal != "" {
		res.Terminal = &n.Terminal
	}
	if n.Session != "" {
		res.Session = &n.Session
	}

	s.mu.Lock()
	e := &entry{notice: n, wire: res}
	if every > 0 {
		e.every, e.until = every, n.At.Add(span)
		until := e.until.Format(time.RFC3339)
		res.RepeatUntil = &until
		id := n.ID
		e.timer = s.after(every, func() { s.remind(id) })
	}
	s.history = append(s.history, e)
	if quiet && !s.muted {
		s.missed = append(s.missed, n.ID)
	}
	s.trimLocked()
	out := clone(res)
	s.mu.Unlock()
	s.changed(out)
	return clone(out), nil
}

// trimLocked takes the oldest notifications out of the history past
// MaxHistory: those that are not open TODOs first, so that what the user has
// to do is not pushed out by news. Call it with s.mu held.
func (s *Service) trimLocked() {
	over := len(s.history) - MaxHistory
	if over <= 0 {
		return
	}
	drop := func(e *entry) bool {
		if over == 0 {
			return false
		}
		over--
		if e.timer != nil {
			e.timer.Stop()
		}
		return true
	}
	s.history = slices.DeleteFunc(s.history, func(e *entry) bool {
		return !(IsTodo(e.wire.Level) && e.wire.Status == Open) && drop(e)
	})
	s.history = slices.DeleteFunc(s.history, drop) // all are open TODOs
}

// TodoLevels are the levels of the notifications that are TODOs: the user
// has something to do for them (an answer, a permission, a failure), until
// they are acknowledged.
var TodoLevels = []string{Error, Attention}

// IsTodo tells whether a notification of level is a TODO.
func IsTodo(level string) bool { return slices.Contains(TodoLevels, level) }

// Todos are the notifications that are TODOs, open or acknowledged, the
// oldest first.
func (s *Service) Todos() []*notify.Notification {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*notify.Notification
	for _, e := range s.history {
		if IsTodo(e.wire.Level) {
			out = append(out, clone(e.wire))
		}
	}
	return out
}

// ListTodos lists the open TODOs, the oldest first.
func (s *Service) ListTodos(context.Context) (*notify.ListTodosResult, error) {
	res := &notify.ListTodosResult{Todos: []*notify.Notification{}}
	for _, n := range s.Todos() {
		if n.Status == Open {
			res.Todos = append(res.Todos, n)
		}
	}
	return res, nil
}

// SetGoBack sets how to go back to the app and the terminal of a session:
// the app does it as for a click on a notification.
func (s *Service) SetGoBack(f func(app, terminal string)) {
	s.mu.Lock()
	s.goBack = f
	s.mu.Unlock()
}

// GoBack goes back to the session the notification of p came from, without
// waiting, and without acknowledging it.
func (s *Service) GoBack(_ context.Context, p *notify.GoBackPayload) (*notify.GoBackResult, error) {
	s.mu.Lock()
	e := s.find(p.ID)
	f := s.goBack
	var app, terminal string
	if e != nil {
		app, terminal = e.notice.App, e.notice.Terminal
		// What the hooks told last of its session, when it did not tell.
		if k, ok := s.sessions[s.keyLocked(e.notice.Source, e.notice.Session)]; ok && e.notice.Source != "" {
			app = cmp.Or(app, k.app)
			terminal = cmp.Or(terminal, k.terminal)
		}
	}
	s.mu.Unlock()
	if e == nil {
		return nil, notify.MakeNotFound(fmt.Errorf("no notification has the id %d", p.ID))
	}
	if f == nil || app == "" {
		return &notify.GoBackResult{Went: false}, nil
	}
	go f(app, terminal)
	return &notify.GoBackResult{Went: true}, nil
}

// Restore puts the TODOs of an earlier run back into the history, before
// the notifications of this run, as they were saved; the IDs given next
// come after theirs. They are not told again, nor snoozed nor repeated.
func (s *Service) Restore(todos []*notify.Notification) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var restored []*entry
	for _, w := range todos {
		if w == nil || !IsTodo(w.Level) || s.find(w.ID) != nil {
			continue
		}
		w = clone(w)
		w.SnoozedUntil, w.RepeatUntil, w.QuietUntil = nil, nil, nil
		n := Notice{ID: w.ID, Title: w.Title, Message: w.Message, Level: w.Level}
		n.At, _ = time.Parse(time.RFC3339, w.At)
		if w.Source != nil {
			n.Source = *w.Source
		}
		if w.App != nil {
			n.App = *w.App
		}
		if w.Todo != nil {
			n.Todo = *w.Todo
		}
		if w.Branch != nil {
			n.Branch = *w.Branch
		}
		if w.Terminal != nil {
			n.Terminal = *w.Terminal
		}
		if w.Session != nil {
			n.Session = *w.Session
		}
		restored = append(restored, &entry{notice: n, wire: w})
		s.nextID = max(s.nextID, w.ID+1)
	}
	slices.SortFunc(restored, func(a, b *entry) int { return cmp.Compare(a.wire.ID, b.wire.ID) })
	s.history = append(restored, s.history...)
	s.trimLocked()
}

// changed tells the watchers of a change of n, a copy.
func (s *Service) changed(n *notify.Notification) {
	s.mu.Lock()
	watchers := slices.Clone(s.watchers)
	s.mu.Unlock()
	for _, f := range watchers {
		f(clone(n))
	}
}

// App is the app of the notification id, brought to the front when the
// user clicks it; "" when not known, or for no such notification.
func (s *Service) App(id int64) string {
	app, _ := s.Origin(id)
	return app
}

// Origin is the app and the terminal in it of the notification id, to go
// back to when the user clicks it; "" for what is not known.
func (s *Service) Origin(id int64) (app, terminal string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.find(id); e != nil {
		return e.notice.App, e.notice.Terminal
	}
	return "", ""
}

// find is the entry of id; call it with s.mu held.
func (s *Service) find(id int64) *entry {
	for _, e := range s.history {
		if e.wire.ID == id {
			return e
		}
	}
	return nil
}

// Ack acknowledges the notification of p.ID, or the open notifications of
// p.Source: they are not told again.
func (s *Service) Ack(_ context.Context, p *notify.AckPayload) (*notify.AckResult, error) {
	if (p.ID == nil) == (p.Source == nil) {
		return nil, notify.MakeBadRequest(errors.New("give either id or source"))
	}
	if p.ID != nil && (p.App != nil || p.Branch != nil || p.Terminal != nil || p.Session != nil || p.ToolEnded != nil) {
		return nil, notify.MakeBadRequest(errors.New("app, branch, terminal, session and tool_ended go with source, not id"))
	}
	session := ""
	if p.Session != nil {
		session = *p.Session
	}
	var done []*notify.Notification
	s.mu.Lock()
	if p.ID != nil {
		e := s.find(*p.ID)
		if e == nil {
			s.mu.Unlock()
			return nil, notify.MakeNotFound(fmt.Errorf("no notification has the id %d", *p.ID))
		}
		if e.wire.Status == Open {
			done = append(done, s.ackLocked(e))
		}
	} else {
		// With a session, the ones of other sessions of the same source
		// stay: the user answered in one of them.
		for _, e := range s.history {
			if e.wire.Status == Open && e.notice.Source == *p.Source &&
				(session == "" || e.notice.Session == "" || e.notice.Session == session) {
				done = append(done, s.ackLocked(e))
			}
		}
	}
	s.mu.Unlock()
	// The open ones of a source are acknowledged by the hooks when the user
	// answers in the session.
	// The hooks tell there where the session runs, as when they send: it
	// is known again soon after a restart of the app.
	if p.Source != nil && *p.Source != "" {
		key := s.key(*p.Source, session)
		s.sessionOf(key, p.App, p.Branch, p.Terminal)
		s.answered(key, s.now(), p.ToolEnded != nil && *p.ToolEnded)
	}
	res := &notify.AckResult{Acknowledged: []int64{}}
	for _, n := range done {
		res.Acknowledged = append(res.Acknowledged, n.ID)
		s.changed(n)
	}
	return res, nil
}

// ackLocked acknowledges e and returns a copy of it; call it with s.mu held.
func (s *Service) ackLocked(e *entry) *notify.Notification {
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	e.wire.Status = Acknowledged
	at := s.now().Format(time.RFC3339)
	e.wire.AcknowledgedAt = &at
	e.wire.SnoozedUntil = nil
	e.wire.RepeatUntil = nil
	return clone(e.wire)
}

// Snooze tells the notification of p again after p.Minutes, as the user
// asked. A snooze of a notification snoozed already replaces it; an
// acknowledged notification is opened again.
func (s *Service) Snooze(_ context.Context, p *notify.SnoozePayload) (*notify.Notification, error) {
	d := time.Duration(p.Minutes) * time.Minute
	s.mu.Lock()
	e := s.find(p.ID)
	if e == nil {
		s.mu.Unlock()
		return nil, notify.MakeNotFound(fmt.Errorf("no notification has the id %d", p.ID))
	}
	if e.timer != nil {
		e.timer.Stop()
	}
	id := p.ID
	e.timer = s.after(d, func() { s.remind(id) })
	e.wire.Status = Open
	e.wire.AcknowledgedAt = nil
	until := s.now().Add(d).Format(time.RFC3339)
	e.wire.SnoozedUntil = &until
	out := clone(e.wire)
	s.mu.Unlock()
	s.changed(out)
	return clone(out), nil
}

// remind tells the notification of id again, when its snooze is over or
// its repeat comes, unless it was acknowledged meanwhile; then it sets the
// timer of the next time of its repeat, if any.
func (s *Service) remind(id int64) {
	s.mu.Lock()
	e := s.find(id)
	now := s.now()
	if e == nil || e.wire.Status != Open || (e.wire.SnoozedUntil == nil && !e.repeating(now)) {
		s.mu.Unlock()
		return
	}
	e.timer = nil
	e.wire.SnoozedUntil = nil
	e.wire.Reminded++
	n, muted := e.notice, s.muted || s.quietLocked(now)
	if s.quietLocked(now) && !s.muted && !slices.Contains(s.missed, id) {
		s.missed = append(s.missed, id)
	}
	if e.every > 0 {
		n = escalate(n, e.wire.Reminded)
	}
	switch {
	case e.repeating(now.Add(e.every)):
		e.timer = s.after(e.every, func() { s.remind(id) })
	case e.every > 0:
		e.wire.RepeatUntil = nil // over
	}
	s.mu.Unlock()
	if !muted {
		s.presenter.Present(context.Background(), n)
	}
	s.mu.Lock()
	out := clone(e.wire)
	s.mu.Unlock()
	s.changed(out)
}

// escalate makes n stronger the more times it was told again by its
// repeat: a flash of the screen from the second time, a voice from the
// third.
func escalate(n Notice, reminded int) Notice {
	n.Channels = slices.Clone(n.Channels)
	if reminded >= 1 && !slices.Contains(n.Channels, Flash) {
		n.Channels = append(n.Channels, Flash)
	}
	if reminded >= 2 && !slices.Contains(n.Channels, Speech) {
		n.Channels = append(n.Channels, Speech)
	}
	return n
}

// clone is a copy of n that the caller may keep.
func clone(n *notify.Notification) *notify.Notification {
	c := *n
	c.Channels = slices.Clone(n.Channels)
	if n.Source != nil {
		src := *n.Source
		c.Source = &src
	}
	if n.App != nil {
		app := *n.App
		c.App = &app
	}
	if n.AcknowledgedAt != nil {
		u := *n.AcknowledgedAt
		c.AcknowledgedAt = &u
	}
	if n.SnoozedUntil != nil {
		u := *n.SnoozedUntil
		c.SnoozedUntil = &u
	}
	if n.RepeatUntil != nil {
		u := *n.RepeatUntil
		c.RepeatUntil = &u
	}
	if n.QuietUntil != nil {
		u := *n.QuietUntil
		c.QuietUntil = &u
	}
	return &c
}

// noticeOf is the notice of p, with the style of its level for what p
// leaves out, and its session.
func (s *Service) noticeOf(p *notify.SendPayload) (Notice, sessionKey) {
	s.mu.Lock()
	styles := s.styles
	s.mu.Unlock()
	level := p.Level
	st, ok := styles[level]
	if !ok {
		level, st = Info, styles[Info]
	}
	n := Notice{
		At:       s.now(),
		Title:    st.Title,
		Message:  strings.TrimSpace(p.Message),
		Level:    level,
		Channels: st.Channels,
		Sound:    st.Sound,
	}
	if p.Title != nil && strings.TrimSpace(*p.Title) != "" {
		n.Title = strings.TrimSpace(*p.Title)
	}
	if p.Source != nil {
		n.Source = strings.TrimSpace(*p.Source)
	}
	if p.Session != nil {
		n.Session = *p.Session
	}
	key := s.key(n.Source, n.Session)
	n.App, n.Branch, n.Terminal = s.sessionOf(key, p.App, p.Branch, p.Terminal)
	if p.Todo != nil {
		n.Todo = strings.TrimSpace(*p.Todo)
	}
	if p.Channels != nil {
		n.Channels = uniq(p.Channels)
	}
	if p.Sound != nil {
		n.Sound = *p.Sound
		if p.Channels == nil && !slices.Contains(n.Channels, Sound) {
			n.Channels = append(slices.Clone(n.Channels), Sound)
		}
	}
	if slices.Contains(n.Channels, Sound) && n.Sound == "" {
		n.Sound = "Glass"
	}
	n.Channels = slices.Clone(n.Channels)
	return n, key
}

// sessionOf is the app, the branch and the terminal of a notification of
// the session of key: each the one it tells, which is kept for the
// session, or else the one kept.
func (s *Service) sessionOf(key sessionKey, app, branch, terminal *string) (string, string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	source := key.source
	before, known := s.sessions[key]
	kept := s.getLocked(key)
	if app != nil && *app != "" {
		kept.app = *app
	}
	if branch != nil && strings.TrimSpace(*branch) != "" {
		kept.branch = strings.TrimSpace(*branch)
	}
	if terminal != nil && *terminal != "" {
		kept.terminal = *terminal
	}
	if source != "" && kept != before && (known || kept != (session{})) {
		s.keepLocked(key, kept)
	}
	if source == "" { // nothing kept: only what it tells
		kept = session{}
		if app != nil {
			kept.app = *app
		}
		if branch != nil {
			kept.branch = strings.TrimSpace(*branch)
		}
		if terminal != nil {
			kept.terminal = *terminal
		}
	}
	return kept.app, kept.branch, kept.terminal
}

// List returns the notifications sent, the newest first.
func (s *Service) List(_ context.Context, p *notify.ListPayload) (*notify.NotificationList, error) {
	limit := p.Limit
	if limit <= 0 {
		limit = 20
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	res := &notify.NotificationList{Notifications: []*notify.Notification{}}
	for i := len(s.history) - 1; i >= 0 && len(res.Notifications) < limit; i-- {
		res.Notifications = append(res.Notifications, clone(s.history[i].wire))
	}
	return res, nil
}

func uniq(xs []string) []string {
	var out []string
	for _, x := range xs {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
