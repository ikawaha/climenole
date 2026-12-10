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
		k, _ := s.SessionOf(source, "")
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
	if k, _ := s.SessionOf("proj", ""); k.State != Finished {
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

func TestListSessionsAndGoBack(t *testing.T) {
	ctx := context.Background()
	s := New(&recorder{})
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	s.Send(ctx, &notify.SendPayload{Message: "Pick a name", Level: Attention, Todo: ptr("Choose the name"),
		Source: ptr("a"), Branch: ptr("main"), App: ptr("com.apple.Terminal"), Terminal: ptr("tty:/dev/ttys001")})
	at = at.Add(time.Minute)
	s.Ack(ctx, &notify.AckPayload{Source: ptr("b")})

	res, err := s.ListSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sessions) != 2 {
		t.Fatalf("ListSessions = %+v, want 2", res.Sessions)
	}
	a := res.Sessions[0]
	if a.Source != "a" || a.State != Waiting || a.Branch == nil || *a.Branch != "main" ||
		a.Todo == nil || *a.Todo != "Choose the name" || a.Since != "2026-12-09T10:00:00Z" {
		t.Errorf("first = %+v, want a, waiting", a)
	}
	if b := res.Sessions[1]; b.Source != "b" || b.State != Working || b.Branch != nil || b.Todo != nil {
		t.Errorf("second = %+v, want b, working", b)
	}

	went := make(chan [2]string, 1)
	s.SetGoBack(func(app, terminal string) { went <- [2]string{app, terminal} })
	if r, err := s.GoBackToSession(ctx, &notify.GoBackToSessionPayload{Source: "a"}); err != nil || !r.Went {
		t.Fatalf("GoBackToSession(a) = %+v, %v; want went", r, err)
	}
	if got := <-went; got != [2]string{"com.apple.Terminal", "tty:/dev/ttys001"} {
		t.Errorf("went to %v", got)
	}
	// b has no app: the hooks have not told where it runs.
	if r, _ := s.GoBackToSession(ctx, &notify.GoBackToSessionPayload{Source: "b"}); r.Went {
		t.Error("went to a session of no app")
	}
	if _, err := s.GoBackToSession(ctx, &notify.GoBackToSessionPayload{Source: "none"}); err == nil {
		t.Error("no error for no session")
	}
}

func TestAckTellsWhere(t *testing.T) {
	// After a restart of the app, the session is known again when the
	// user answers: the hooks tell where it runs with the acknowledgement.
	ctx := context.Background()
	s := New(&recorder{})
	went := make(chan [2]string, 1)
	s.SetGoBack(func(app, terminal string) { went <- [2]string{app, terminal} })
	if _, err := s.Ack(ctx, &notify.AckPayload{Source: ptr("proj"), App: ptr("dev.herdr.app"),
		Branch: ptr("main"), Terminal: ptr("herdr:t1k")}); err != nil {
		t.Fatal(err)
	}
	k, ok := s.SessionOf("proj", "")
	if !ok || k.State != Working || k.App != "dev.herdr.app" || k.Branch != "main" || k.Terminal != "herdr:t1k" {
		t.Fatalf("session = %+v, %v; want working, with where it runs", k, ok)
	}
	if r, err := s.GoBackToSession(ctx, &notify.GoBackToSessionPayload{Source: "proj"}); err != nil || !r.Went {
		t.Fatalf("GoBackToSession = %+v, %v; want went", r, err)
	}
	if got := <-went; got != [2]string{"dev.herdr.app", "herdr:t1k"} {
		t.Errorf("went to %v", got)
	}
	// Without them, what was kept stays.
	s.Ack(ctx, &notify.AckPayload{Source: ptr("proj")})
	if k, _ := s.SessionOf("proj", ""); k.App != "dev.herdr.app" {
		t.Errorf("app = %q after an ack without it", k.App)
	}
	// They go with source, not id.
	n, _ := s.Send(ctx, &notify.SendPayload{Message: "x", Level: Attention})
	if _, err := s.Ack(ctx, &notify.AckPayload{ID: &n.ID, App: ptr("dev.herdr.app")}); err == nil {
		t.Error("no error for app with id")
	}
}

func TestSessionsOfTheSameSource(t *testing.T) {
	// Two sessions of Claude Code in the same directory, told apart by the
	// IDs the hooks tell.
	ctx := context.Background()
	s := New(&recorder{})
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	send := func(session, level, message string) *notify.Notification {
		t.Helper()
		p := &notify.SendPayload{Message: message, Level: level, Source: ptr("proj")}
		if session != "" { // from the hooks
			p.Session, p.Terminal = ptr(session), ptr("tty:/dev/ttys00"+session)
		}
		n, err := s.Send(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	state := func(session string) string {
		t.Helper()
		k, _ := s.SessionOf("proj", session)
		return k.State
	}

	a := send("1", Attention, "Claude needs your permission")
	at = at.Add(time.Second)
	b := send("2", Attention, "Claude needs your permission")
	if len(b.Channels) == 0 {
		t.Error("the same of another session was taken for a double")
	}
	if l := s.Sessions(); len(l) != 2 {
		t.Fatalf("sessions = %+v, want 2", l)
	}

	// The user answers in 1: only its notification goes, and only it works.
	at = at.Add(time.Minute)
	res, err := s.Ack(ctx, &notify.AckPayload{Source: ptr("proj"), Session: ptr("1")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Acknowledged) != 1 || res.Acknowledged[0] != a.ID {
		t.Errorf("acknowledged %v, want only %d", res.Acknowledged, a.ID)
	}
	if state("1") != Working || state("2") != Waiting {
		t.Errorf("states 1 = %s, 2 = %s; want working and waiting", state("1"), state("2"))
	}

	// What Claude sends by the tool goes to the session told of last, and
	// an answer in any session of the source acknowledges it.
	at = at.Add(time.Minute)
	c := send("", Error, "The tests failed")
	if state("1") != Failed || state("2") != Waiting {
		t.Errorf("states 1 = %s, 2 = %s; want the tool's to the last told of", state("1"), state("2"))
	}
	res, _ = s.Ack(ctx, &notify.AckPayload{Source: ptr("proj"), Session: ptr("2")})
	if len(res.Acknowledged) != 2 || res.Acknowledged[0] != b.ID || res.Acknowledged[1] != c.ID {
		t.Errorf("acknowledged %v, want %d and %d", res.Acknowledged, b.ID, c.ID)
	}

	// Going back to a session by its ID.
	went := make(chan string, 1)
	s.SetGoBack(func(_, terminal string) { went <- terminal })
	s.Send(ctx, &notify.SendPayload{Message: "x", Source: ptr("proj"), Session: ptr("1"), App: ptr("com.apple.Terminal")})
	at = at.Add(time.Second)
	s.Send(ctx, &notify.SendPayload{Message: "y", Source: ptr("proj"), Session: ptr("2"), App: ptr("com.apple.Terminal")})
	if r, err := s.GoBackToSession(ctx, &notify.GoBackToSessionPayload{Source: "proj", Session: ptr("1")}); err != nil || !r.Went {
		t.Fatalf("GoBackToSession = %+v, %v", r, err)
	}
	if got := <-went; got != "tty:/dev/ttys001" {
		t.Errorf("went to %q, want the terminal of 1", got)
	}
	if _, err := s.GoBackToSession(ctx, &notify.GoBackToSessionPayload{Source: "proj", Session: ptr("3")}); err == nil {
		t.Error("no error for no such session")
	}
	// And to a notification Claude sent by the tool: the session it went
	// to when it was sent, though another was told of since.
	s.GoBack(ctx, &notify.GoBackPayload{ID: c.ID})
	if got := <-went; got != "tty:/dev/ttys001" {
		t.Errorf("went to %q, want the terminal of 1", got)
	}
}

func TestSessionTakesOver(t *testing.T) {
	ctx := context.Background()
	s := New(&recorder{})
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }

	// Told of before the hooks told IDs: the first session with an ID takes
	// it over.
	s.Send(ctx, &notify.SendPayload{Message: "Pick a name", Level: Attention, Source: ptr("proj"), Todo: ptr("Choose")})
	at = at.Add(time.Second)
	s.Send(ctx, &notify.SendPayload{Message: "Claude is waiting", Level: Attention, Source: ptr("proj"),
		Session: ptr("1"), Terminal: ptr("herdr:p1")})
	l := s.Sessions()
	if len(l) != 1 || l[0].ID != "1" || l[0].State != Waiting || l[0].Todo != "Choose" {
		t.Fatalf("sessions = %+v, want 1 waiting, with the todo told before", l)
	}

	// A new session in the same terminal (/clear) ends the one before; one
	// in another terminal does not.
	at = at.Add(time.Second)
	s.Send(ctx, &notify.SendPayload{Message: "Claude finished", Level: Success, Source: ptr("proj"),
		Session: ptr("2"), Terminal: ptr("herdr:p2")})
	at = at.Add(time.Second)
	s.Send(ctx, &notify.SendPayload{Message: "Claude finished", Level: Success, Source: ptr("proj"),
		Session: ptr("3"), Terminal: ptr("herdr:p1")})
	var ids []string
	for _, k := range s.Sessions() {
		ids = append(ids, k.ID)
	}
	if len(ids) != 2 || ids[0] != "3" || ids[1] != "2" {
		t.Errorf("sessions %v, want 3 and 2", ids)
	}

	// The list of the API tells them apart.
	res, _ := s.ListSessions(ctx)
	for _, w := range res.Sessions {
		if w.Session == nil || w.Terminal == nil {
			t.Errorf("session %+v without its ID or terminal", w)
		}
	}
}

func TestStalled(t *testing.T) {
	ctx := context.Background()
	s, r, ft, _ := newTestService()
	at := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	// fire runs the timers that are set, as when their time comes.
	fire := func() {
		t.Helper()
		timers := ft.timers
		ft.timers = nil
		for _, x := range timers {
			if !x.stopped {
				x.stopped = true
				x.f()
			}
		}
	}
	src, id := ptr("proj"), ptr("s1")
	answer := func() {
		t.Helper()
		if _, err := s.Ack(ctx, &notify.AckPayload{Source: src, Session: id}); err != nil {
			t.Fatal(err)
		}
	}
	started := func() {
		t.Helper()
		if err := s.ToolStarted(ctx, &notify.ToolStartedPayload{Source: "proj", Session: id}); err != nil {
			t.Fatal(err)
		}
	}
	ended := func() {
		t.Helper()
		if _, err := s.Ack(ctx, &notify.AckPayload{Source: src, Session: id, ToolEnded: ptr(true)}); err != nil {
			t.Fatal(err)
		}
	}
	state := func() Session {
		t.Helper()
		k, _ := s.SessionOf("proj", "s1")
		return k
	}

	// Without PreToolUse, a session is never taken to have stalled: a long
	// build would look so.
	answer()
	at = at.Add(time.Hour)
	fire()
	if k := state(); k.State != Working {
		t.Fatalf("without PreToolUse: %s, want working", k.State)
	}

	// While a tool runs (two at a time, one ending first), it has not
	// stalled.
	answer()
	started()
	started()
	at = at.Add(time.Minute)
	ended()
	at = at.Add(time.Hour)
	fire()
	if k := state(); k.State != Working {
		t.Fatalf("while a tool runs: %s, want working", k.State)
	}

	// Nothing moves after the tools ended: it stalled, told once, since
	// the last that moved.
	ended()
	last := at
	at = at.Add(4 * time.Minute)
	fire() // too early: set again for the rest
	if k := state(); k.State != Working {
		t.Fatalf("after 4 minutes: %s, want working", k.State)
	}
	at = at.Add(time.Minute)
	fire()
	k := state()
	if k.State != Stalled || !k.Since.Equal(last) {
		t.Fatalf("after 5 minutes: %+v, want stalled since %v", k, last)
	}
	if n := r.got[len(r.got)-1]; n.Level != Warning || n.Message != "Claude has not moved for 5 minutes" || n.Session != "s1" {
		t.Errorf("told %+v, want a warning of the session", n)
	}
	told := len(r.got)
	at = at.Add(time.Hour)
	fire()
	if len(r.got) != told {
		t.Error("told again")
	}
	if l := s.Sessions(); len(l) != 1 || l[0].State != Stalled {
		t.Errorf("sessions = %+v", l)
	}

	// It moves again: working; the end of the turn is still told.
	started()
	if k := state(); k.State != Working {
		t.Errorf("after a tool started: %s, want working", k.State)
	}
	ended()
	at = at.Add(time.Minute)
	n, _ := s.Send(ctx, &notify.SendPayload{Message: "Claude finished", Level: Success, Source: src, Session: id})
	if len(n.Channels) == 0 || state().State != Finished {
		t.Errorf("end of the turn: %+v, %s; want told and finished", n, state().State)
	}

	// A stalled session finishes, and 0 turns it off.
	answer()
	started()
	ended()
	at = at.Add(10 * time.Minute)
	fire()
	if state().State != Stalled {
		t.Fatalf("%s, want stalled", state().State)
	}
	s.Send(ctx, &notify.SendPayload{Message: "Claude finished", Level: Success, Source: src, Session: id})
	if state().State != Finished {
		t.Errorf("%s, want finished", state().State)
	}
	s.SetStallAfter(0)
	answer()
	started()
	ended()
	at = at.Add(time.Hour)
	fire()
	if state().State != Working {
		t.Errorf("with 0: %s, want working", state().State)
	}
}

func TestSessionEnded(t *testing.T) {
	ctx := context.Background()
	s := New(&recorder{})
	at := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	send := func(session, level, message string) *notify.Notification {
		t.Helper()
		p := &notify.SendPayload{Message: message, Level: level, Source: ptr("proj")}
		if session != "" { // from the hooks
			p.Session, p.Terminal = ptr(session), ptr("tty:/dev/ttys00"+session)
		}
		n, err := s.Send(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		at = at.Add(time.Second)
		return n
	}
	open := func() []int64 {
		t.Helper()
		res, _ := s.ListTodos(ctx)
		var ids []int64
		for _, n := range res.Todos {
			ids = append(ids, n.ID)
		}
		return ids
	}
	end := func(session string) {
		t.Helper()
		if err := s.SessionEnded(ctx, &notify.SessionEndedPayload{Source: "proj", Session: ptr(session)}); err != nil {
			t.Fatal(err)
		}
	}

	a := send("1", Attention, "Claude needs your permission")
	b := send("2", Error, "The build failed")
	c := send("", Error, "The tests failed") // by the tool: no session

	// 1 ends: only its TODO goes; the one of the tool may be of 2, which
	// is still there.
	end("1")
	if got := open(); len(got) != 2 || got[0] != b.ID || got[1] != c.ID {
		t.Errorf("open = %v, want %d and %d", got, b.ID, c.ID)
	}
	if _, ok := s.SessionOf("proj", "1"); ok {
		t.Error("the session ended is still known")
	}
	if l := s.Sessions(); len(l) != 1 || l[0].ID != "2" {
		t.Errorf("sessions = %+v, want only 2", l)
	}

	// 2, the last of the source, ends: the one of the tool goes too.
	end("2")
	if got := open(); len(got) != 0 {
		t.Errorf("open = %v, want none", got)
	}
	if l := s.Sessions(); len(l) != 0 {
		t.Errorf("sessions = %+v, want none", l)
	}
	if n := s.find(a.ID); n.wire.Status != Acknowledged {
		t.Errorf("%d is %s, want acknowledged", a.ID, n.wire.Status)
	}

	// A session not known (the app restarted) ends: nothing fails.
	end("3")

	// A session that waits with nothing open (its notification was
	// acknowledged by a click), killed without SessionEnd: the user
	// forgets it.
	d := send("4", Attention, "Claude is waiting for your input")
	s.Ack(ctx, &notify.AckPayload{ID: ptr(d.ID)})
	if k, _ := s.SessionOf("proj", "4"); k.State != Waiting {
		t.Fatalf("4 = %+v, want waiting", k)
	}
	end("4")
	if l := s.Sessions(); len(l) != 0 {
		t.Errorf("sessions = %+v, want none", l)
	}

	// And one whose ID is not known.
	send("", Attention, "Claude is waiting for you")
	if err := s.SessionEnded(ctx, &notify.SessionEndedPayload{Source: "proj"}); err != nil {
		t.Fatal(err)
	}
	if l, got := s.Sessions(), open(); len(l) != 0 || len(got) != 0 {
		t.Errorf("sessions = %+v, open = %v; want none", l, got)
	}
}
