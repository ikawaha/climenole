// Package service implements the notify service: it keeps the history of the
// notifications, chooses how each is told from its level, and hands it to a
// Presenter, which tells it on this Mac.
package service

import (
	"context"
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

	mu       sync.Mutex
	muted    bool
	nextID   int64
	history  []*notify.Notification // the oldest first
	last     Notice
	watchers []func(*notify.Notification)
}

var _ notify.Service = (*Service)(nil)

// New returns a service that tells the notifications with p.
func New(p Presenter) *Service {
	return &Service{presenter: p, styles: DefaultStyles(), now: time.Now, nextID: 1}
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

// Watch calls f with each notification sent, after it is told.
func (s *Service) Watch(f func(*notify.Notification)) {
	s.mu.Lock()
	s.watchers = append(s.watchers, f)
	s.mu.Unlock()
}

// Send tells the user the notification of p.
func (s *Service) Send(ctx context.Context, p *notify.SendPayload) (*notify.Notification, error) {
	n := s.noticeOf(p)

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
	}
	if n.Source != "" {
		res.Source = &n.Source
	}

	s.mu.Lock()
	s.history = append(s.history, res)
	if len(s.history) > MaxHistory {
		s.history = slices.Delete(s.history, 0, len(s.history)-MaxHistory)
	}
	watchers := slices.Clone(s.watchers)
	s.mu.Unlock()
	for _, f := range watchers {
		f(res)
	}
	return res, nil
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
		res.Notifications = append(res.Notifications, s.history[i])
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
