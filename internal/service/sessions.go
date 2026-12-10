package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	notify "github.com/ikawaha/climenole/gen/notify"
)

// The states of a session of Claude, as its notifications and the hooks
// tell.
const (
	// Waiting: Claude waits for the user (an attention notification).
	Waiting = "waiting"
	// Working: the user answered in the session (a hook acknowledged its
	// notifications), and Claude works.
	Working = "working"
	// Finished: Claude finished (a success notification, as the Stop hook
	// sends at the end of each turn).
	Finished = "finished"
	// Failed: a task of the session failed (an error notification).
	Failed = "failed"
	// Stalled: Claude works, but no tool runs and nothing moved for a while
	// (SetStallAfter). Only for the sessions whose hooks tell when their
	// tools start (PreToolUse): without, a long build would look stalled.
	Stalled = "stalled"
)

// DefaultStallAfter is how long a working session in which nothing moves
// is taken to have stalled, by default.
const DefaultStallAfter = 5 * time.Minute

// sessionTTL is how long a session is listed after the last that was told
// of it: a session that was closed is told of no more.
const sessionTTL = 12 * time.Hour

// Session is the state of a session of Claude, by its source and its ID.
type Session struct {
	Source, Branch, Terminal, App string
	// ID is the ID of the session of Claude Code, as the hooks tell; ""
	// when they did not.
	ID    string
	State string
	// Since is when it came to its state.
	Since time.Time
	// Todo and Message are what it waits for, or why it failed: the ones
	// of the notification that told it.
	Todo, Message string
	// Updated is the last time the session was told of.
	Updated time.Time
}

// sessionKey is a session: its source, and its ID when the hooks told it,
// which tells apart the sessions that run in the same directory.
type sessionKey struct{ source, id string }

// keyLocked is the session of a notification of source and the session
// id: the one of id, or, when id is not known (Claude sent it by the tool),
// the session of source told of last; call it with s.mu held.
func (s *Service) keyLocked(source, id string) sessionKey {
	if id != "" || source == "" {
		return sessionKey{source, id}
	}
	var key sessionKey
	var last time.Time
	found := false
	for k, v := range s.sessions {
		if k.source != source {
			continue
		}
		if !found || v.updated.After(last) || (v.updated.Equal(last) && k.id < key.id) {
			key, last, found = k, v.updated, true
		}
	}
	if !found {
		return sessionKey{source, ""}
	}
	return key
}

// key is keyLocked, taking s.mu.
func (s *Service) key(source, id string) sessionKey {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keyLocked(source, id)
}

// getLocked is what is kept of the session of key: for a session the hooks
// tell the ID of for the first time, what was kept of its source without
// one (before the hooks told IDs), which it takes over; call it with s.mu
// held.
func (s *Service) getLocked(key sessionKey) session {
	if k, ok := s.sessions[key]; ok || key.id == "" {
		return k
	}
	return s.sessions[sessionKey{key.source, ""}]
}

// turnGuess is how long a turn is taken to last when the session has not
// told when it began: without the hook of UserPromptSubmit.
const turnGuess = 2 * time.Minute

// again tells whether n tells nothing new of its session, which the hooks
// send after Claude told it by the tool:
//
//   - a success when something more than info was told in the same turn
//     (the Stop hook at the end of each turn, after Claude told that it
//     finished, waits or failed);
//   - an attention without todo while the session waits already (the
//     Notification hook of Claude Code, after Claude told what it waits
//     for).
func (s *Service) again(key sessionKey, n Notice) bool {
	if key.source == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.getLocked(key)
	switch n.Level {
	case Success:
		if k.told.IsZero() {
			return false
		}
		if k.turn.IsZero() {
			return n.At.Sub(k.told) < turnGuess
		}
		return !k.told.Before(k.turn)
	case Attention:
		return n.Todo == "" && k.state == Waiting
	}
	return false
}

// DefaultQuietTurn is how short a turn is not told to have finished, by
// default.
const DefaultQuietTurn = 30 * time.Second

// quick tells whether n is a success that ends a turn shorter than
// quietTurn: the user answered in the session a moment ago, and is likely
// still looking. A turn whose start is not known (without the hook of
// UserPromptSubmit) is told.
func (s *Service) quick(key sessionKey, n Notice) bool {
	if key.source == "" || n.Level != Success {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.getLocked(key)
	return s.quietTurn > 0 && k.state == Working && n.At.Sub(k.since) < s.quietTurn
}

// track keeps what n tells of the state of its session. Waiting and Failed
// stay until the user answers in the session: the Stop hook, which tells
// success at the end of each turn, comes after the notification of Claude
// that it waits, or that it failed.
func (s *Service) track(key sessionKey, n Notice) {
	if key.source == "" {
		return
	}
	s.mu.Lock()
	k := s.getLocked(key)
	switch n.Level {
	case Attention:
		if k.state != Waiting {
			k.state, k.since, k.todo = Waiting, n.At, ""
		}
		// A notification without todo (from the hooks) keeps the todo
		// Claude gave before for the same wait.
		if n.Todo != "" {
			k.todo = n.Todo
		}
		k.message = n.Message
	case Error:
		if k.state != Failed {
			k.state, k.since = Failed, n.At
		}
		k.todo, k.message = n.Todo, n.Message
	case Success:
		if k.state == "" || k.state == Working || k.state == Stalled {
			k.state, k.since, k.todo, k.message = Finished, n.At, "", ""
		}
		k.tools = 0
	default:
		// Something came of it: it moves again.
		if k.state == Stalled {
			k.state, k.since = Working, n.At
		}
	}
	k.updated, k.active = n.At, n.At
	if n.Level != Info {
		k.told = n.At
	}
	s.keepLocked(key, k)
	s.mu.Unlock()
}

// answered keeps that the user answered in the session of key, or that a
// tool of it ended (toolEnded): Claude works.
func (s *Service) answered(key sessionKey, at time.Time, toolEnded bool) {
	s.mu.Lock()
	k := s.getLocked(key)
	if k.state != Working {
		k.state, k.since, k.todo, k.message = Working, at, "", ""
	}
	if toolEnded {
		k.tools = max(k.tools-1, 0)
	} else {
		k.tools = 0 // a new turn: what did not end is over
	}
	k.updated, k.turn, k.active = at, at, at
	s.keepLocked(key, k)
	s.mu.Unlock()
}

// ToolStarted keeps that a tool of a session starts (the PreToolUse hook):
// it works, and is not taken to have stalled until the tool ends.
func (s *Service) ToolStarted(_ context.Context, p *notify.ToolStartedPayload) error {
	id := ""
	if p.Session != nil {
		id = *p.Session
	}
	at := s.now()
	s.mu.Lock()
	key := s.keyLocked(p.Source, id)
	k := s.getLocked(key)
	switch k.state {
	case "", Finished, Stalled:
		k.state, k.since, k.todo, k.message = Working, at, "", ""
	}
	k.pre = true
	k.tools++
	k.updated, k.active = at, at
	s.keepLocked(key, k)
	s.mu.Unlock()
	return nil
}

// SessionEnded keeps that a session of Claude ended (the SessionEnd hook,
// or the user, of a session killed without it):
// nobody is left to answer its open notifications, so they are
// acknowledged, and the session is listed no more. The open notifications
// whose session is not known (Claude sent them by the tool) are
// acknowledged too when no other session of the source is left, as they
// may be of one still running.
func (s *Service) SessionEnded(_ context.Context, p *notify.SessionEndedPayload) error {
	id := ""
	if p.Session != nil {
		id = *p.Session
	}
	key := sessionKey{p.Source, id}
	var done []*notify.Notification
	s.mu.Lock()
	if t := s.stallTimers[key]; t != nil {
		t.Stop()
		delete(s.stallTimers, key)
	}
	delete(s.sessions, key)
	others := false
	for k := range s.sessions {
		others = others || k.source == p.Source
	}
	for _, e := range s.history {
		if e.wire.Status == Open && e.notice.Source == p.Source &&
			(e.notice.Session == id || (e.notice.Session == "" && !others)) {
			done = append(done, s.ackLocked(e))
		}
	}
	s.mu.Unlock()
	for _, n := range done {
		s.changed(n)
	}
	return nil
}

// SetStallAfter sets how long a working session in which nothing moves is
// taken to have stalled; 0 for never.
func (s *Service) SetStallAfter(d time.Duration) {
	s.mu.Lock()
	s.stallAfter = d
	for key, k := range s.sessions {
		s.armLocked(key, k)
	}
	s.mu.Unlock()
}

// SetStallMessage sets the message that tells a session stalled for the
// minutes; the app gives it in its language.
func (s *Service) SetStallMessage(f func(minutes int) string) {
	s.mu.Lock()
	s.stallMessage = f
	s.mu.Unlock()
}

// armLocked sets the timer that tells whether the session of key, k, has
// stalled, when it may; call it with s.mu held.
func (s *Service) armLocked(key sessionKey, k session) {
	if t := s.stallTimers[key]; t != nil {
		t.Stop()
		delete(s.stallTimers, key)
	}
	if s.stallAfter <= 0 || !k.pre || k.state != Working || k.tools > 0 {
		return
	}
	left := max(s.stallAfter-s.now().Sub(k.active), 0)
	s.stallTimers[key] = s.after(left, func() { s.checkStall(key) })
}

// checkStall tells that the session of key stalled, once, if nothing moved
// in it since its timer was set.
func (s *Service) checkStall(key sessionKey) {
	s.mu.Lock()
	k, ok := s.sessions[key]
	now := s.now()
	if !ok || s.stallAfter <= 0 || !k.pre || k.state != Working || k.tools > 0 {
		s.mu.Unlock()
		return
	}
	if left := s.stallAfter - now.Sub(k.active); left > 0 {
		s.stallTimers[key] = s.after(left, func() { s.checkStall(key) })
		s.mu.Unlock()
		return
	}
	delete(s.stallTimers, key)
	k.state, k.since = Stalled, k.active
	s.sessions[key] = k
	msg := s.stallMessage(int(s.stallAfter.Round(time.Minute) / time.Minute))
	s.mu.Unlock()
	p := &notify.SendPayload{Level: Warning, Message: msg, Source: &key.source}
	if key.id != "" {
		p.Session = &key.id
	}
	// Not news of the turn: the end of it is still told.
	if _, err := s.send(context.Background(), p, false); err != nil {
		return
	}
}

// keepLocked keeps k for key, emptying the sessions when they are too
// many. A session whose ID the hooks tell takes the place of the one kept
// of its source without an ID, and of the one of another ID in the same
// terminal: a new session of Claude Code there (/clear, or claude started
// again) is the end of the one before.
func (s *Service) keepLocked(key sessionKey, k session) {
	if key.id != "" {
		delete(s.sessions, sessionKey{key.source, ""})
		if k.terminal != "" {
			for other, v := range s.sessions {
				if other.source == key.source && other.id != key.id && v.terminal == k.terminal {
					delete(s.sessions, other)
				}
			}
		}
	}
	if _, ok := s.sessions[key]; !ok && len(s.sessions) >= maxSessions {
		clear(s.sessions)
	}
	s.sessions[key] = k
	s.armLocked(key, k)
}

// Sessions are the sessions told of within sessionTTL whose state is known:
// the waiting ones first, the one that waits the longest first; then the
// failed, the stalled, the working and the finished ones, the latest first.
func (s *Service) Sessions() []Session {
	now := s.now()
	s.mu.Lock()
	var list []Session
	for key, k := range s.sessions {
		if k.state == "" || now.Sub(k.updated) > sessionTTL {
			continue
		}
		list = append(list, k.public(key))
	}
	s.mu.Unlock()
	rank := map[string]int{Waiting: 0, Failed: 1, Stalled: 2, Working: 3, Finished: 4}
	slices.SortFunc(list, func(a, b Session) int {
		if c := cmp.Compare(rank[a.State], rank[b.State]); c != 0 {
			return c
		}
		if a.State == Waiting {
			return cmp.Or(a.Since.Compare(b.Since), cmp.Compare(a.Source, b.Source), cmp.Compare(a.ID, b.ID))
		}
		return cmp.Or(b.Since.Compare(a.Since), cmp.Compare(a.Source, b.Source), cmp.Compare(a.ID, b.ID))
	})
	return list
}

// public is the Session of k, the session of key.
func (k session) public(key sessionKey) Session {
	return Session{Source: key.source, ID: key.id, Branch: k.branch, Terminal: k.terminal, App: k.app,
		State: k.state, Since: k.since, Todo: k.todo, Message: k.message, Updated: k.updated}
}

// SessionOf is the session of source and id, or, when id is "", the
// session of source told of last; false when none is known.
func (s *Service) SessionOf(source, id string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := s.keyLocked(source, id)
	k, ok := s.sessions[key]
	if !ok {
		return Session{}, false
	}
	return k.public(key), true
}

// ListSessions lists the sessions as Sessions does.
func (s *Service) ListSessions(context.Context) (*notify.ListSessionsResult, error) {
	res := &notify.ListSessionsResult{Sessions: []*notify.Session{}}
	for _, k := range s.Sessions() {
		w := &notify.Session{Source: k.Source, State: k.State,
			Since: k.Since.Format(time.RFC3339), Updated: k.Updated.Format(time.RFC3339)}
		if k.ID != "" {
			w.Session = &k.ID
		}
		if k.Branch != "" {
			w.Branch = &k.Branch
		}
		if k.Terminal != "" {
			w.Terminal = &k.Terminal
		}
		if k.Todo != "" {
			w.Todo = &k.Todo
		}
		if k.Message != "" {
			w.Message = &k.Message
		}
		res.Sessions = append(res.Sessions, w)
	}
	return res, nil
}

// GoBackToSession goes back to the session of p.Source and p.Session (or
// the one told of last, without p.Session), without waiting.
func (s *Service) GoBackToSession(_ context.Context, p *notify.GoBackToSessionPayload) (*notify.GoBackToSessionResult, error) {
	id := ""
	if p.Session != nil {
		id = *p.Session
	}
	k, ok := s.SessionOf(p.Source, id)
	if !ok {
		if id != "" {
			return nil, notify.MakeNotFound(fmt.Errorf("no session has the source %q and the session %q", p.Source, id))
		}
		return nil, notify.MakeNotFound(fmt.Errorf("no session has the source %q", p.Source))
	}
	s.mu.Lock()
	f := s.goBack
	s.mu.Unlock()
	if f == nil || k.App == "" {
		return &notify.GoBackToSessionResult{Went: false}, nil
	}
	go f(k.App, k.Terminal)
	return &notify.GoBackToSessionResult{Went: true}, nil
}
