// Package service implements the notify service: it keeps the history of the
// notifications, chooses how each is told from its level, and hands it to a
// Presenter, which tells it on this Mac.
package service

import (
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

	mu       sync.Mutex
	muted    bool
	nextID   int64
	history  []*entry // the oldest first
	last     Notice
	watchers []func(*notify.Notification)
}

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
		presenter: p, styles: DefaultStyles(), now: time.Now, nextID: 1,
		after: func(d time.Duration, f func()) Timer { return time.AfterFunc(d, f) },
	}
}

// SetMuted mutes or unmutes the notifications: muted ones are kept in the
// history but not told.
func (s *Service) SetMuted(muted bool) {
	s.mu.Lock()
	s.muted = muted
	s.mu.Unlock()
}

// Muted tells whether the notifications are muted.
func (s *Service) Muted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.muted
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
	n := s.noticeOf(p)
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
	muted := s.muted
	dup := s.last.Message == n.Message && s.last.Title == n.Title && s.last.Source == n.Source &&
		n.At.Sub(s.last.At) < dedupWindow
	n.ID = s.nextID
	s.nextID++
	if !dup {
		s.last = n
	}
	s.mu.Unlock()

	told := []string{}
	if !muted && !dup {
		if c := s.presenter.Present(ctx, n); c != nil {
			told = c
		}
	}
	res := &notify.Notification{
		ID:       n.ID,
		At:       n.At.Format(time.RFC3339),
		Title:    n.Title,
		Message:  n.Message,
		Level:    n.Level,
		Channels: told,
		Muted:    muted,
		Status:   Open,
	}
	if n.Source != "" {
		res.Source = &n.Source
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
	if over := len(s.history) - MaxHistory; over > 0 {
		for _, e := range s.history[:over] {
			if e.timer != nil {
				e.timer.Stop()
			}
		}
		s.history = slices.Delete(s.history, 0, over)
	}
	out := clone(res)
	s.mu.Unlock()
	s.changed(out)
	return clone(out), nil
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
		for _, e := range s.history {
			if e.wire.Status == Open && e.notice.Source == *p.Source {
				done = append(done, s.ackLocked(e))
			}
		}
	}
	s.mu.Unlock()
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
	n, muted := e.notice, s.muted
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
	if n.SnoozedUntil != nil {
		u := *n.SnoozedUntil
		c.SnoozedUntil = &u
	}
	if n.RepeatUntil != nil {
		u := *n.RepeatUntil
		c.RepeatUntil = &u
	}
	return &c
}

// noticeOf is the notice of p, with the style of its level for what p
// leaves out.
func (s *Service) noticeOf(p *notify.SendPayload) Notice {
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
	return n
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
