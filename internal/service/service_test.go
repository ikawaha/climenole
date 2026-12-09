package service

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	notify "github.com/ikawaha/climenole/gen/notify"
)

type recorder struct{ got []Notice }

func (r *recorder) Present(_ context.Context, n Notice) []string {
	r.got = append(r.got, n)
	return n.Channels
}

func ptr[T any](v T) *T { return &v }

func TestSendStyles(t *testing.T) {
	tests := []struct {
		name         string
		p            notify.SendPayload
		wantTitle    string
		wantChannels []string
		wantSound    string
	}{
		{"info", notify.SendPayload{Message: "m", Level: Info}, "Claude", []string{Notification}, ""},
		{"attention", notify.SendPayload{Message: "m", Level: Attention}, "Waiting for you", []string{Banner, Sound, Flash}, "Ping"},
		{"title and channels", notify.SendPayload{Message: "m", Level: Error, Title: ptr("T"), Channels: []string{Speech, Speech}}, "T", []string{Speech}, "Basso"},
		{"sound adds the channel", notify.SendPayload{Message: "m", Level: Info, Sound: ptr("Tink")}, "Claude", []string{Notification, Sound}, "Tink"},
		{"unknown level", notify.SendPayload{Message: "m", Level: "x"}, "Claude", []string{Notification}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &recorder{}
			s := New(r)
			res, err := s.Send(context.Background(), &tt.p)
			if err != nil {
				t.Fatal(err)
			}
			n := r.got[0]
			if n.Title != tt.wantTitle || !slices.Equal(n.Channels, tt.wantChannels) || n.Sound != tt.wantSound {
				t.Errorf("got %q %v %q, want %q %v %q", n.Title, n.Channels, n.Sound, tt.wantTitle, tt.wantChannels, tt.wantSound)
			}
			if !slices.Equal(res.Channels, tt.wantChannels) {
				t.Errorf("result channels %v", res.Channels)
			}
		})
	}
	// The styles are not changed by a notification.
	if got := DefaultStyles()[Info].Channels; !slices.Equal(got, []string{Notification}) {
		t.Errorf("styles changed: %v", got)
	}
}

func TestMutedAndDedup(t *testing.T) {
	r := &recorder{}
	s := New(r)
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	ctx := context.Background()

	s.SetMuted(true)
	res, _ := s.Send(ctx, &notify.SendPayload{Message: "a", Level: Info})
	if !res.Muted || len(res.Channels) != 0 || len(r.got) != 0 {
		t.Fatalf("muted: %+v, presented %d", res, len(r.got))
	}
	s.SetMuted(false)
	s.Send(ctx, &notify.SendPayload{Message: "b", Level: Info})
	res, _ = s.Send(ctx, &notify.SendPayload{Message: "b", Level: Info})
	if len(r.got) != 1 || len(res.Channels) != 0 {
		t.Fatalf("a duplicate was told: %d", len(r.got))
	}
	now = now.Add(dedupWindow)
	s.Send(ctx, &notify.SendPayload{Message: "b", Level: Info})
	if len(r.got) != 2 {
		t.Fatalf("the same message after the window was not told")
	}

	l, _ := s.List(ctx, &notify.ListPayload{Limit: 2})
	if len(l.Notifications) != 2 || l.Notifications[0].ID != 4 || l.Notifications[1].ID != 3 {
		t.Fatalf("list: %+v", l.Notifications)
	}
}

func TestHistoryLimit(t *testing.T) {
	s := New(&recorder{})
	for i := 0; i < MaxHistory+10; i++ {
		s.Send(context.Background(), &notify.SendPayload{Message: string(rune('a' + i%26)), Level: Info})
	}
	l, _ := s.List(context.Background(), &notify.ListPayload{Limit: 1000})
	if len(l.Notifications) != MaxHistory || l.Notifications[0].ID != MaxHistory+10 {
		t.Fatalf("history: %d, newest %d", len(l.Notifications), l.Notifications[0].ID)
	}
}

func TestSetStyles(t *testing.T) {
	r := &recorder{}
	s := New(r)
	st := DefaultStyles()[Success]
	st.Channels = []string{Speech}
	s.SetStyles(map[string]Style{Success: st})
	s.Send(context.Background(), &notify.SendPayload{Message: "m", Level: Success})
	s.Send(context.Background(), &notify.SendPayload{Message: "m2", Level: Info})
	if got := r.got[0].Channels; !slices.Equal(got, []string{Speech}) {
		t.Errorf("success: %v", got)
	}
	if got := r.got[1].Channels; !slices.Equal(got, []string{Notification}) {
		t.Errorf("info changed: %v", got)
	}
}

// fakeTimers are timers that fire when the test says.
type fakeTimers struct {
	timers []*fakeTimer
}

type fakeTimer struct {
	d       time.Duration
	f       func()
	stopped bool
}

func (t *fakeTimer) Stop() bool { t.stopped = true; return true }

func (ft *fakeTimers) after(d time.Duration, f func()) Timer {
	t := &fakeTimer{d: d, f: f}
	ft.timers = append(ft.timers, t)
	return t
}

// fire runs the last timer, unless it was stopped.
func (ft *fakeTimers) fire() {
	t := ft.timers[len(ft.timers)-1]
	if !t.stopped {
		t.f()
	}
}

func newTestService() (*Service, *recorder, *fakeTimers, *[]*notify.Notification) {
	r := &recorder{}
	s := New(r)
	ft := &fakeTimers{}
	s.after = ft.after
	var seen []*notify.Notification
	s.Watch(func(n *notify.Notification) { seen = append(seen, n) })
	return s, r, ft, &seen
}

func TestSnoozeAndRemind(t *testing.T) {
	ctx := context.Background()
	s, r, ft, seen := newTestService()
	n, _ := s.Send(ctx, &notify.SendPayload{Message: "m", Level: Attention, Source: ptr("proj")})
	if n.Status != Open || n.Reminded != 0 || n.SnoozedUntil != nil {
		t.Fatalf("sent: %+v", n)
	}

	sn, err := s.Snooze(ctx, &notify.SnoozePayload{ID: n.ID, Minutes: 5})
	if err != nil {
		t.Fatal(err)
	}
	if sn.SnoozedUntil == nil || ft.timers[0].d != 5*time.Minute {
		t.Fatalf("snoozed: %+v, timer %v", sn, ft.timers[0].d)
	}
	ft.fire()
	if len(r.got) != 2 || r.got[1].ID != n.ID {
		t.Fatalf("not told again: %d presented", len(r.got))
	}
	l, _ := s.List(ctx, &notify.ListPayload{Limit: 1})
	if got := l.Notifications[0]; got.Reminded != 1 || got.SnoozedUntil != nil || got.Status != Open {
		t.Fatalf("after the reminder: %+v", got)
	}
	// send, snooze, remind
	if len(*seen) != 3 {
		t.Errorf("watchers told %d times, want 3", len(*seen))
	}

	if _, err := s.Snooze(ctx, &notify.SnoozePayload{ID: 99, Minutes: 5}); err == nil {
		t.Error("snoozed a notification that does not exist")
	}
}

func TestAck(t *testing.T) {
	ctx := context.Background()
	s, r, ft, seen := newTestService()
	a, _ := s.Send(ctx, &notify.SendPayload{Message: "a", Level: Attention, Source: ptr("proj")})
	b, _ := s.Send(ctx, &notify.SendPayload{Message: "b", Level: Warning, Source: ptr("proj")})
	c, _ := s.Send(ctx, &notify.SendPayload{Message: "c", Level: Success, Source: ptr("other")})

	// A snoozed notification acknowledged is not told again.
	s.Snooze(ctx, &notify.SnoozePayload{ID: a.ID, Minutes: 5})
	res, err := s.Ack(ctx, &notify.AckPayload{Source: ptr("proj")})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Acknowledged, []int64{a.ID, b.ID}) {
		t.Fatalf("acknowledged %v", res.Acknowledged)
	}
	ft.fire()
	if len(r.got) != 3 {
		t.Fatalf("an acknowledged notification was told again")
	}
	last := (*seen)[len(*seen)-1]
	if last.ID != b.ID || last.Status != Acknowledged {
		t.Errorf("watchers were told %+v", last)
	}

	// Again: nothing open of proj; by id: idempotent.
	res, _ = s.Ack(ctx, &notify.AckPayload{Source: ptr("proj")})
	if len(res.Acknowledged) != 0 {
		t.Errorf("acknowledged twice: %v", res.Acknowledged)
	}
	res, _ = s.Ack(ctx, &notify.AckPayload{ID: &c.ID})
	if !slices.Equal(res.Acknowledged, []int64{c.ID}) {
		t.Errorf("by id: %v", res.Acknowledged)
	}
	res, _ = s.Ack(ctx, &notify.AckPayload{ID: &c.ID})
	if len(res.Acknowledged) != 0 {
		t.Errorf("by id twice: %v", res.Acknowledged)
	}

	// Errors.
	if _, err := s.Ack(ctx, &notify.AckPayload{}); err == nil {
		t.Error("neither id nor source")
	}
	if _, err := s.Ack(ctx, &notify.AckPayload{ID: &c.ID, Source: ptr("x")}); err == nil {
		t.Error("both id and source")
	}
	missing := int64(99)
	if _, err := s.Ack(ctx, &notify.AckPayload{ID: &missing}); err == nil {
		t.Error("an id that does not exist")
	}

	// A snooze opens an acknowledged notification again.
	sn, _ := s.Snooze(ctx, &notify.SnoozePayload{ID: c.ID, Minutes: 1})
	if sn.Status != Open {
		t.Errorf("snoozed after ack: %+v", sn)
	}
}

func TestRemindWhileMuted(t *testing.T) {
	ctx := context.Background()
	s, r, ft, _ := newTestService()
	n, _ := s.Send(ctx, &notify.SendPayload{Message: "m", Level: Attention})
	s.Snooze(ctx, &notify.SnoozePayload{ID: n.ID, Minutes: 5})
	s.SetMuted(true)
	ft.fire()
	if len(r.got) != 1 {
		t.Errorf("told while muted")
	}
}

func TestRepeat(t *testing.T) {
	ctx := context.Background()
	s, r, ft, _ := newTestService()
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	// tick fires the last timer after its duration.
	tick := func() {
		t.Helper()
		last := ft.timers[len(ft.timers)-1]
		now = now.Add(last.d)
		ft.fire()
	}

	n, err := s.Send(ctx, &notify.SendPayload{Message: "approve", Level: Warning, Source: ptr("proj"),
		Repeat: &notify.Repeat{EveryMinutes: 10, ForMinutes: 30}})
	if err != nil {
		t.Fatal(err)
	}
	if n.RepeatUntil == nil || *n.RepeatUntil != "2026-12-08T15:30:00Z" || ft.timers[0].d != 10*time.Minute {
		t.Fatalf("sent: %+v", n)
	}
	if !slices.Equal(r.got[0].Channels, []string{Banner, Sound}) {
		t.Fatalf("first time: %v", r.got[0].Channels)
	}

	tick() // 15:10
	if !slices.Equal(r.got[1].Channels, []string{Banner, Sound, Flash}) {
		t.Errorf("second time: %v", r.got[1].Channels)
	}
	tick() // 15:20
	if !slices.Equal(r.got[2].Channels, []string{Banner, Sound, Flash, Speech}) {
		t.Errorf("third time: %v", r.got[2].Channels)
	}
	tick() // 15:30: the last one, at until
	if len(r.got) != 4 {
		t.Fatalf("told %d times, want 4", len(r.got))
	}
	l, _ := s.List(ctx, &notify.ListPayload{Limit: 1})
	if got := l.Notifications[0]; got.RepeatUntil != nil || got.Reminded != 3 || got.Status != Open {
		t.Errorf("after the repeat: %+v", got)
	}
	timers := len(ft.timers)
	tick() // the last timer again: nothing is set after until
	if len(ft.timers) != timers || len(r.got) != 4 {
		t.Errorf("told after until")
	}
}

func TestRepeatStopsOnAck(t *testing.T) {
	ctx := context.Background()
	s, r, ft, _ := newTestService()
	n, _ := s.Send(ctx, &notify.SendPayload{Message: "m", Level: Attention, Source: ptr("proj"),
		Repeat: &notify.Repeat{EveryMinutes: 1, ForMinutes: 60}})
	s.Ack(ctx, &notify.AckPayload{Source: ptr("proj")})
	ft.fire()
	if len(r.got) != 1 {
		t.Errorf("told after it was acknowledged")
	}
	l, _ := s.List(ctx, &notify.ListPayload{Limit: 1})
	if l.Notifications[0].RepeatUntil != nil || l.Notifications[0].ID != n.ID {
		t.Errorf("repeat_until kept after ack: %+v", l.Notifications[0])
	}
}

func TestRepeatLimits(t *testing.T) {
	ctx := context.Background()
	s, _, _, _ := newTestService()
	if _, err := s.Send(ctx, &notify.SendPayload{Message: "m", Level: Attention,
		Repeat: &notify.Repeat{EveryMinutes: 10, ForMinutes: 5}}); err == nil {
		t.Error("for shorter than every")
	}
	for i := 0; i < MaxRepeats; i++ {
		if _, err := s.Send(ctx, &notify.SendPayload{Message: string(rune('a' + i)), Level: Attention,
			Repeat: &notify.Repeat{EveryMinutes: 1, ForMinutes: 10}}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.Send(ctx, &notify.SendPayload{Message: "one too many", Level: Attention,
		Repeat: &notify.Repeat{EveryMinutes: 1, ForMinutes: 10}})
	if err == nil {
		t.Fatal("more than MaxRepeats repeat")
	}
	// Without repeat, it is sent.
	if _, err := s.Send(ctx, &notify.SendPayload{Message: "plain", Level: Info}); err != nil {
		t.Error(err)
	}
	// One acknowledged makes room.
	s.Ack(ctx, &notify.AckPayload{ID: ptr(int64(1))})
	if _, err := s.Send(ctx, &notify.SendPayload{Message: "now", Level: Attention,
		Repeat: &notify.Repeat{EveryMinutes: 1, ForMinutes: 10}}); err != nil {
		t.Error(err)
	}
}

func TestQuiet(t *testing.T) {
	ctx := context.Background()
	s, r, ft, _ := newTestService()
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	var states []*notify.Quiet
	s.WatchQuiet(func(q *notify.Quiet) { states = append(states, q) })

	q, _ := s.SetQuiet(ctx, &notify.SetQuietPayload{Minutes: 60})
	if q.QuietUntil == nil || *q.QuietUntil != "2026-12-08T16:00:00Z" || q.Muted {
		t.Fatalf("quiet: %+v", q)
	}
	quietTimer := ft.timers[len(ft.timers)-1]
	if quietTimer.d != time.Hour {
		t.Fatalf("quiet timer %v", quietTimer.d)
	}

	a, _ := s.Send(ctx, &notify.SendPayload{Message: "a", Level: Attention, Source: ptr("p")})
	b, _ := s.Send(ctx, &notify.SendPayload{Message: "b", Level: Error, Source: ptr("p")})
	s.Send(ctx, &notify.SendPayload{Message: "c", Level: Success, Source: ptr("q")})
	if len(r.got) != 0 {
		t.Fatalf("told while quiet: %d", len(r.got))
	}
	if !a.Muted || a.QuietUntil == nil || len(a.Channels) != 0 {
		t.Errorf("sent while quiet: %+v", a)
	}
	s.Ack(ctx, &notify.AckPayload{ID: &b.ID}) // acknowledged meanwhile: not summed up

	// A snooze that comes while quiet is not told.
	s.Snooze(ctx, &notify.SnoozePayload{ID: a.ID, Minutes: 5})
	now = now.Add(5 * time.Minute)
	ft.timers[len(ft.timers)-1].f()
	if len(r.got) != 0 {
		t.Fatalf("a snooze was told while quiet")
	}

	// It ends: one summary of the open ones (a and c).
	now = now.Add(time.Hour)
	quietTimer.f()
	if len(r.got) != 1 || r.got[0].Message != "2 notifications came while it was quiet" {
		t.Fatalf("summary: %+v", r.got)
	}
	if got, _ := s.GetQuiet(ctx); got.QuietUntil != nil {
		t.Errorf("still quiet: %+v", got)
	}
	if len(states) != 2 || states[0].QuietUntil == nil || states[1].QuietUntil != nil {
		t.Errorf("watchers: %+v", states)
	}

	// After it: told again.
	s.Send(ctx, &notify.SendPayload{Message: "d", Level: Info})
	if len(r.got) != 2 {
		t.Errorf("not told after quiet")
	}
}

func TestQuietEndsEarlyAndNothingMissed(t *testing.T) {
	ctx := context.Background()
	s, r, _, _ := newTestService()
	s.SetSummary(func(n int) Notice { return Notice{Message: fmt.Sprint(n), Channels: []string{Banner}} })
	s.SetQuiet(ctx, &notify.SetQuietPayload{Minutes: 30})
	s.Send(ctx, &notify.SendPayload{Message: "a", Level: Info})
	q, _ := s.SetQuiet(ctx, &notify.SetQuietPayload{Minutes: 0})
	if q.QuietUntil != nil {
		t.Fatalf("not ended: %+v", q)
	}
	if len(r.got) != 1 || r.got[0].Message != "1" {
		t.Fatalf("summary with SetSummary: %+v", r.got)
	}
	// Ending when it is not quiet does nothing.
	s.SetQuiet(ctx, &notify.SetQuietPayload{Minutes: 0})
	if len(r.got) != 1 {
		t.Errorf("a summary without quiet")
	}
	// Muted (until unmuted) is not summed up.
	s.SetMuted(true)
	s.SetQuiet(ctx, &notify.SetQuietPayload{Minutes: 30})
	s.Send(ctx, &notify.SendPayload{Message: "b", Level: Info})
	s.SetQuiet(ctx, &notify.SetQuietPayload{Minutes: 0})
	if len(r.got) != 1 {
		t.Errorf("a summary while muted")
	}
}

func TestApp(t *testing.T) {
	ctx := context.Background()
	s, r, _, _ := newTestService()
	// A hook tells the app of the session of proj.
	hook, _ := s.Send(ctx, &notify.SendPayload{Message: "done", Level: Success, Source: ptr("proj"), App: ptr("com.apple.Terminal")})
	if hook.App == nil || *hook.App != "com.apple.Terminal" || r.got[0].App != "com.apple.Terminal" {
		t.Fatalf("hook: %+v, notice %+v", hook, r.got[0])
	}
	// Claude tells of the same source by MCP, without an app.
	mcp, _ := s.Send(ctx, &notify.SendPayload{Message: "waiting", Level: Attention, Source: ptr("proj")})
	if mcp.App == nil || *mcp.App != "com.apple.Terminal" || s.App(mcp.ID) != "com.apple.Terminal" {
		t.Errorf("mcp: %+v", mcp)
	}
	// Another source has no app, nor a notification of no source.
	other, _ := s.Send(ctx, &notify.SendPayload{Message: "x", Source: ptr("other")})
	none, _ := s.Send(ctx, &notify.SendPayload{Message: "y"})
	if other.App != nil || none.App != nil || s.App(other.ID) != "" {
		t.Errorf("other %+v, none %+v", other, none)
	}
	// The session moved to another app: the latest wins.
	s.Send(ctx, &notify.SendPayload{Message: "moved", Source: ptr("proj"), App: ptr("dev.herdr.app")})
	last, _ := s.Send(ctx, &notify.SendPayload{Message: "again", Source: ptr("proj")})
	if s.App(last.ID) != "dev.herdr.app" || s.App(mcp.ID) != "com.apple.Terminal" {
		t.Errorf("latest %q, before %q", s.App(last.ID), s.App(mcp.ID))
	}
	if s.App(999) != "" {
		t.Error("no such notification")
	}
}

func TestTodos(t *testing.T) {
	ctx := context.Background()
	s, _, _, _ := newTestService()
	todo, _ := s.Send(ctx, &notify.SendPayload{Message: "permission?", Level: Attention, Source: ptr("proj"), App: ptr("com.apple.Terminal")})
	failed, _ := s.Send(ctx, &notify.SendPayload{Message: "failed", Level: Error})
	s.Send(ctx, &notify.SendPayload{Message: "done", Level: Success})

	got := s.Todos()
	if len(got) != 2 || got[0].ID != todo.ID || got[1].ID != failed.ID {
		t.Fatalf("todos: %+v", got)
	}
	if got[0].AcknowledgedAt != nil {
		t.Errorf("open with acknowledged_at: %+v", got[0])
	}
	s.Ack(ctx, &notify.AckPayload{ID: &failed.ID})
	if got := s.Todos()[1]; got.Status != Acknowledged || got.AcknowledgedAt == nil {
		t.Errorf("acknowledged: %+v", got)
	}
	// A snooze opens it again.
	sn, _ := s.Snooze(ctx, &notify.SnoozePayload{ID: failed.ID, Minutes: 5})
	if sn.AcknowledgedAt != nil {
		t.Errorf("snoozed: %+v", sn)
	}

	// The open TODOs stay past the limit of the history; the news goes.
	for i := range MaxHistory {
		s.Send(ctx, &notify.SendPayload{Message: fmt.Sprint("news ", i), Level: Info})
	}
	l, _ := s.List(ctx, &notify.ListPayload{Limit: MaxHistory})
	if n := len(l.Notifications); n != MaxHistory {
		t.Errorf("history of %d", n)
	}
	if got := s.Todos(); len(got) != 2 || got[0].ID != todo.ID {
		t.Errorf("todos pushed out: %+v", got)
	}

	// Another run restores them, after which IDs go on.
	saved := s.Todos()
	s2, r2, _, _ := newTestService()
	s2.Restore(saved)
	s2.Restore(saved) // twice is once
	got = s2.Todos()
	if len(got) != 2 || got[0].ID != todo.ID || got[0].App == nil || *got[0].App != "com.apple.Terminal" || got[1].SnoozedUntil != nil {
		t.Fatalf("restored: %+v", got)
	}
	if s2.App(todo.ID) != "com.apple.Terminal" || len(r2.got) != 0 {
		t.Errorf("app %q, told %d", s2.App(todo.ID), len(r2.got))
	}
	next, _ := s2.Send(ctx, &notify.SendPayload{Message: "next"})
	if next.ID <= saved[1].ID {
		t.Errorf("next id %d, after %d", next.ID, saved[1].ID)
	}
	if res, err := s2.Ack(ctx, &notify.AckPayload{Source: ptr("proj")}); err != nil || len(res.Acknowledged) != 1 {
		t.Errorf("ack of a restored one: %+v, %v", res, err)
	}
}

func TestTodoText(t *testing.T) {
	ctx := context.Background()
	s, r, _, _ := newTestService()
	n, _ := s.Send(ctx, &notify.SendPayload{Message: "The migration waits.", Level: Attention, Todo: ptr("  Approve the plan ")})
	if n.Todo == nil || *n.Todo != "Approve the plan" || r.got[0].Todo != "Approve the plan" {
		t.Fatalf("todo: %+v, notice %+v", n, r.got[0])
	}
	if got := r.got[0].Text(); got != "Approve the plan\nThe migration waits." {
		t.Errorf("text %q", got)
	}
	if got := (Notice{Message: "m"}).Text(); got != "m" {
		t.Errorf("text with no todo %q", got)
	}
	s2, _, _, _ := newTestService()
	s2.Restore(s.Todos())
	if got := s2.Todos(); got[0].Todo == nil || *got[0].Todo != "Approve the plan" {
		t.Errorf("restored %+v", got[0])
	}
}

func TestBranch(t *testing.T) {
	ctx := context.Background()
	s, r, _, _ := newTestService()
	// A hook tells the branch of the session of proj; Claude's notification
	// of proj by MCP gets it.
	s.Send(ctx, &notify.SendPayload{Message: "done", Level: Success, Source: ptr("proj"), Branch: ptr("feat/todo"), App: ptr("dev.herdr.app")})
	n, _ := s.Send(ctx, &notify.SendPayload{Message: "waiting", Level: Attention, Source: ptr("proj")})
	if n.Branch == nil || *n.Branch != "feat/todo" || r.got[1].Where() != "proj · feat/todo" || s.App(n.ID) != "dev.herdr.app" {
		t.Fatalf("mcp: %+v, where %q", n, r.got[1].Where())
	}
	// A hook of another branch keeps the app it told before.
	s.Send(ctx, &notify.SendPayload{Message: "x", Source: ptr("proj"), Branch: ptr("main")})
	last, _ := s.Send(ctx, &notify.SendPayload{Message: "y", Source: ptr("proj")})
	if *last.Branch != "main" || s.App(last.ID) != "dev.herdr.app" {
		t.Errorf("after main: %+v, app %q", last, s.App(last.ID))
	}
	// No source: no branch kept, only the one told.
	none, _ := s.Send(ctx, &notify.SendPayload{Message: "z", Branch: ptr("b")})
	other, _ := s.Send(ctx, &notify.SendPayload{Message: "w"})
	if *none.Branch != "b" || other.Branch != nil {
		t.Errorf("none %+v, other %+v", none, other)
	}
	if got := (Notice{Branch: "b"}).Where(); got != "" {
		t.Errorf("where with no source %q", got)
	}
	s2, _, _, _ := newTestService()
	s2.Restore(s.Todos())
	if got := s2.Todos(); *got[0].Branch != "feat/todo" {
		t.Errorf("restored %+v", got[0])
	}
}

func TestOrigin(t *testing.T) {
	ctx := context.Background()
	s, _, _, _ := newTestService()
	s.Send(ctx, &notify.SendPayload{Message: "done", Source: ptr("proj"), App: ptr("dev.herdr.app"), Terminal: ptr("herdr:t1k")})
	n, _ := s.Send(ctx, &notify.SendPayload{Message: "waiting", Level: Attention, Source: ptr("proj")})
	if app, term := s.Origin(n.ID); app != "dev.herdr.app" || term != "herdr:t1k" || n.Terminal == nil {
		t.Errorf("origin %q %q, %+v", app, term, n)
	}
	// A session in another terminal of the same source: the latest wins.
	s.Send(ctx, &notify.SendPayload{Message: "x", Source: ptr("proj"), Terminal: ptr("herdr:t2")})
	last, _ := s.Send(ctx, &notify.SendPayload{Message: "y", Source: ptr("proj")})
	if _, term := s.Origin(last.ID); term != "herdr:t2" {
		t.Errorf("latest %q", term)
	}
	if app, term := s.Origin(999); app != "" || term != "" {
		t.Errorf("no such: %q %q", app, term)
	}
}

func TestListTodosAndGoBack(t *testing.T) {
	ctx := context.Background()
	s := New(&recorder{})
	send := func(p *notify.SendPayload) int64 {
		t.Helper()
		n, err := s.Send(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return n.ID
	}
	a := send(&notify.SendPayload{Message: "Pick a name", Level: Attention, Source: ptr("proj"),
		App: ptr("com.apple.Terminal"), Terminal: ptr("tty:/dev/ttys001")})
	send(&notify.SendPayload{Message: "Done", Level: Success, Source: ptr("proj")})
	b := send(&notify.SendPayload{Message: "2 tests failed", Level: Error, Source: ptr("proj")})
	c := send(&notify.SendPayload{Message: "Allow Bash", Level: Attention})
	s.Ack(ctx, &notify.AckPayload{ID: &c})

	res, err := s.ListTodos(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, n := range res.Todos {
		ids = append(ids, n.ID)
	}
	if len(ids) != 2 || ids[0] != a || ids[1] != b {
		t.Errorf("ListTodos = %v, want the open ones, the oldest first: %d, %d", ids, a, b)
	}

	// Without the app, it does not go back.
	if r, err := s.GoBack(ctx, &notify.GoBackPayload{ID: a}); err != nil || r.Went {
		t.Errorf("GoBack without the app = %+v, %v; want not went", r, err)
	}
	went := make(chan [2]string, 1)
	s.SetGoBack(func(app, terminal string) { went <- [2]string{app, terminal} })
	// b did not tell its app: the one of its session.
	if r, err := s.GoBack(ctx, &notify.GoBackPayload{ID: b}); err != nil || !r.Went {
		t.Fatalf("GoBack = %+v, %v; want went", r, err)
	}
	if got := <-went; got != [2]string{"com.apple.Terminal", "tty:/dev/ttys001"} {
		t.Errorf("went to %v", got)
	}
	// c has no session nor app.
	if r, _ := s.GoBack(ctx, &notify.GoBackPayload{ID: c}); r.Went {
		t.Error("GoBack went for a notification of no app")
	}
	if _, err := s.GoBack(ctx, &notify.GoBackPayload{ID: 999}); err == nil {
		t.Error("GoBack of no notification: no error")
	}
	// It does not acknowledge.
	if res, _ := s.ListTodos(ctx); len(res.Todos) != 2 {
		t.Errorf("%d open after GoBack, want 2", len(res.Todos))
	}
}
