package service

import (
	"context"
	"testing"
	"time"

	notify "github.com/ikawaha/climenole/gen/notify"
)

func TestSessions(t *testing.T) {
	s := New(&recorder{})
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	calls := 0
	s.WatchSessions(func() { calls++ })
	send := func(source, level, message, todo string) {
		t.Helper()
		p := &notify.SendPayload{Message: message, Level: level, Source: ptr(source)}
		if todo != "" {
			p.Todo = ptr(todo)
		}
		if _, err := s.Send(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	answer := func(source string) {
		t.Helper()
		if _, err := s.Ack(context.Background(), &notify.AckPayload{Source: ptr(source)}); err != nil {
			t.Fatal(err)
		}
	}
	state := func(source string) Session {
		t.Helper()
		k, _ := s.SessionOf(source)
		return k
	}

	// Claude asks, then the turn ends: it still waits, with the todo it
	// gave, and the message of the hook that came after.
	send("a", Attention, "Pick a name", "Choose the name of the package")
	at = at.Add(time.Second)
	send("a", Attention, "Claude is waiting for your input", "")
	at = at.Add(time.Second)
	send("a", Success, "Claude finished", "")
	if k := state("a"); k.State != Waiting || k.Todo != "Choose the name of the package" ||
		k.Message != "Claude is waiting for your input" || !k.Since.Equal(at.Add(-2*time.Second)) {
		t.Errorf("a = %+v, want waiting since the first, with the todo of Claude", k)
	}

	// The user answers: it works; the end of the turn finishes it.
	at = at.Add(time.Minute)
	answer("a")
	if k := state("a"); k.State != Working || k.Todo != "" || !k.Since.Equal(at) {
		t.Errorf("a = %+v, want working", k)
	}
	at = at.Add(time.Minute)
	send("a", Success, "Claude finished", "")
	if k := state("a"); k.State != Finished {
		t.Errorf("a = %+v, want finished", k)
	}

	// A failure stays through the end of the turn.
	send("b", Error, "2 tests failed", "Look at the tests")
	send("b", Success, "Claude finished", "")
	if k := state("b"); k.State != Failed || k.Message != "2 tests failed" {
		t.Errorf("b = %+v, want failed", k)
	}

	// info tells nothing of the state.
	send("c", Info, "A subagent finished", "")
	if k := state("c"); k.State != "" {
		t.Errorf("c = %+v, want no state", k)
	}

	at = at.Add(time.Minute)
	send("d", Attention, "Allow Bash", "")
	at = at.Add(time.Minute)
	answer("e")
	var got []string
	for _, k := range s.Sessions() {
		got = append(got, k.Source+":"+k.State)
	}
	// The waiting first, then the failed, the working and the finished.
	want := []string{"d:waiting", "b:failed", "e:working", "a:finished"}
	if len(got) != len(want) {
		t.Fatalf("Sessions = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Sessions = %v, want %v", got, want)
		}
	}
	if calls == 0 {
		t.Error("no watcher was called")
	}

	// Answering again while it works tells no watcher.
	n := calls
	answer("e")
	if calls != n {
		t.Errorf("watchers called %d times for no change", calls-n)
	}

	// A session told of no more goes from the list.
	at = at.Add(sessionTTL + time.Minute)
	if l := s.Sessions(); len(l) != 0 {
		t.Errorf("Sessions = %v after the TTL, want none", l)
	}
}

func TestSessionsWaitingOrder(t *testing.T) {
	s := New(&recorder{})
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	s.Send(context.Background(), &notify.SendPayload{Message: "x", Level: Attention, Source: ptr("first")})
	at = at.Add(time.Minute)
	s.Send(context.Background(), &notify.SendPayload{Message: "y", Level: Attention, Source: ptr("second")})
	l := s.Sessions()
	if len(l) != 2 || l[0].Source != "first" || l[1].Source != "second" {
		t.Errorf("Sessions = %+v, want the one that waits the longest first", l)
	}
}

func TestOnceATurn(t *testing.T) {
	ctx := context.Background()
	r := &recorder{}
	s := New(r)
	s.SetQuietTurn(0) // the turns here are short
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	send := func(level, message, todo string) *notify.Notification {
		t.Helper()
		p := &notify.SendPayload{Message: message, Level: level, Source: ptr("proj")}
		if todo != "" {
			p.Todo = ptr(todo)
		}
		n, err := s.Send(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		at = at.Add(5 * time.Second)
		return n
	}
	told := func(want int) {
		t.Helper()
		if len(r.got) != want {
			t.Fatalf("told %d, want %d: %+v", len(r.got), want, r.got)
		}
	}
	s.Ack(ctx, &notify.AckPayload{Source: ptr("proj")}) // the user asks

	// Claude tells it finished; the Stop hook tells nothing new.
	send(Success, "The build passed", "")
	stop := send(Success, "Claude finished", "")
	told(1)
	if len(stop.Channels) != 0 || stop.Status != Acknowledged {
		t.Errorf("the Stop hook = %+v, want kept, not told", stop)
	}

	// The next turn: nothing from Claude, so the Stop hook tells.
	s.Ack(ctx, &notify.AckPayload{Source: ptr("proj")})
	send(Success, "Claude finished", "")
	told(2)

	// Claude asks; the end of the turn and the reminder of the hook that
	// it waits tell nothing new, and are no TODOs of their own.
	s.Ack(ctx, &notify.AckPayload{Source: ptr("proj")})
	send(Attention, "Pick a name", "Choose the name")
	send(Success, "Claude finished", "")
	idle := send(Attention, "Claude is waiting for your input", "")
	told(3)
	if idle.Status != Acknowledged {
		t.Errorf("the reminder of the hook = %+v, want no TODO", idle)
	}
	open := 0
	for _, n := range s.Todos() {
		if n.Status == Open {
			open++
		}
	}
	if open != 1 {
		t.Errorf("%d TODOs open, want the one of Claude", open)
	}

	// A permission asked while it works is told: it waits for the user.
	s.Ack(ctx, &notify.AckPayload{Source: ptr("proj")})
	send(Attention, "Claude needs your permission to use Bash", "")
	told(4)
}

func TestOnceATurnWithoutTheTurn(t *testing.T) {
	// Without the hook of UserPromptSubmit, a turn is taken to last
	// turnGuess.
	ctx := context.Background()
	r := &recorder{}
	s := New(r)
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	s.Send(ctx, &notify.SendPayload{Message: "The build passed", Level: Success, Source: ptr("proj")})
	at = at.Add(10 * time.Second)
	s.Send(ctx, &notify.SendPayload{Message: "Claude finished", Level: Success, Source: ptr("proj")})
	at = at.Add(turnGuess)
	s.Send(ctx, &notify.SendPayload{Message: "Claude finished", Level: Success, Source: ptr("proj")})
	if len(r.got) != 2 || r.got[1].Message != "Claude finished" {
		t.Errorf("told %+v, want the first and the last", r.got)
	}
}

func TestQuietTurn(t *testing.T) {
	ctx := context.Background()
	r := &recorder{}
	s := New(r)
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	send := func(level, message string) *notify.Notification {
		t.Helper()
		n, err := s.Send(ctx, &notify.SendPayload{Message: message, Level: level, Source: ptr("proj")})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	answer := func() {
		t.Helper()
		if _, err := s.Ack(ctx, &notify.AckPayload{Source: ptr("proj")}); err != nil {
			t.Fatal(err)
		}
	}

	// Without the hook of UserPromptSubmit, the start of the turn is not
	// known: told.
	send(Success, "Claude finished")
	if len(r.got) != 1 {
		t.Fatalf("told %d, want 1: the start of the turn is not known", len(r.got))
	}

	// A short turn: kept, not told, and the session finished.
	answer()
	at = at.Add(10 * time.Second)
	if n := send(Success, "Claude finished"); len(n.Channels) != 0 || n.Status != Acknowledged {
		t.Errorf("a short turn = %+v, want kept, not told", n)
	}
	if k, _ := s.SessionOf("proj"); k.State != Finished {
		t.Errorf("session = %+v, want finished", k)
	}

	// The tools used in the turn do not move its start.
	answer()
	for range 4 {
		at = at.Add(10 * time.Second)
		answer() // PostToolUse
	}
	send(Success, "Claude finished")
	if len(r.got) != 2 {
		t.Errorf("told %d, want 2: the turn lasted 40 seconds", len(r.got))
	}

	// A short turn still tells that Claude waits or failed.
	answer()
	at = at.Add(time.Second)
	send(Attention, "Claude needs your permission to use Bash")
	answer() // allowed
	at = at.Add(time.Second)
	send(Error, "2 tests failed")
	if len(r.got) != 4 {
		t.Errorf("told %d, want 4: attention and error are told", len(r.got))
	}

	// 0 tells every turn.
	s.SetQuietTurn(0)
	at = at.Add(time.Minute)
	answer()
	at = at.Add(time.Second)
	send(Success, "Claude finished")
	if len(r.got) != 5 {
		t.Errorf("told %d, want 5 with no quiet turn", len(r.got))
	}
}
