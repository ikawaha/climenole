package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	notify "github.com/ikawaha/climenole/gen/notify"
	"github.com/ikawaha/climenole/internal/service"
)

func todoAt(id int64, at string, ackedAt string) *notify.Notification {
	n := &notify.Notification{ID: id, At: at, Title: "t", Message: "m", Level: service.Attention, Status: service.Open}
	if ackedAt != "" {
		n.Status, n.AcknowledgedAt = service.Acknowledged, &ackedAt
	}
	return n
}

func TestTodoView(t *testing.T) {
	jst := time.FixedZone("JST", 9*3600)
	now := time.Date(2026, 12, 8, 22, 0, 0, 0, jst)
	todos := []*notify.Notification{
		todoAt(1, "2026-12-01T10:00:00+09:00", ""),                          // open, a week old: kept
		todoAt(2, "2026-12-01T11:00:00+09:00", "2026-12-02T09:00:00+09:00"), // done 6 days ago: gone
		todoAt(3, "2026-12-08T09:00:00+09:00", "2026-12-08T10:00:00+09:00"), // done today
		todoAt(4, "2026-12-07T20:00:00+09:00", "2026-12-08T21:00:00+09:00"), // done later today
		todoAt(5, "2026-12-08T21:30:00+09:00", ""),                          // open, today
	}
	sessions := []service.Session{
		{Source: "acron", Branch: "main", State: service.Waiting, Since: now.Add(-12 * time.Minute), Todo: "Approve it", Terminal: "herdr:t1"},
		{Source: "ebira", State: service.Finished, Since: now.Add(-time.Hour)},
	}
	v := viewOf(todos, sessions, now, textsFor("ja"))
	if len(v.Sessions) != 2 || v.Sessions[0].Source != "acron" || v.Sessions[0].State != service.Waiting ||
		v.Sessions[0].Time != "21:48" || v.Sessions[0].Since != "2026-12-08T21:48:00+09:00" || !v.Sessions[0].Go || v.Sessions[1].Go {
		t.Errorf("sessions: %+v", v.Sessions)
	}
	if v.Texts.States[service.Waiting] != "待っています" {
		t.Errorf("states: %+v", v.Texts.States)
	}
	if len(v.Open) != 2 || v.Open[0].ID != 5 || v.Open[1].ID != 1 {
		t.Fatalf("open: %+v", v.Open)
	}
	if v.Open[0].Time != "21:30" || v.Open[1].Time != "12/1 10:00" {
		t.Errorf("times: %q, %q", v.Open[0].Time, v.Open[1].Time)
	}
	if len(v.Done) != 2 || v.Done[0].ID != 4 || v.Done[1].ID != 3 || v.Done[0].Time != "21:00" {
		t.Errorf("done: %+v", v.Done)
	}
	if v.Texts.Title != "TODO" {
		t.Errorf("texts: %+v", v.Texts)
	}
	if got := kept(todos, now); len(got) != 4 {
		t.Errorf("kept %d", len(got))
	}
}

func TestTodoStore(t *testing.T) {
	st := &todoStore{path: filepath.Join(t.TempDir(), "state", "todos.json")}
	if got := st.load(); got != nil {
		t.Errorf("no file: %v", got)
	}
	now := time.Now()
	old := now.Add(-4 * 24 * time.Hour).Format(time.RFC3339)
	src, todo := "proj", "Approve it"
	open := todoAt(1, old, "")
	branch := "feat/todo"
	open.Source, open.Todo, open.Branch = &src, &todo, &branch
	st.save([]*notify.Notification{open, todoAt(2, old, old)}, now)
	got := st.load()
	if len(got) != 1 || got[0].ID != 1 || got[0].Source == nil || *got[0].Source != "proj" || got[0].Status != service.Open || got[0].Todo == nil || *got[0].Todo != "Approve it" || got[0].Branch == nil || *got[0].Branch != "feat/todo" {
		t.Errorf("loaded %+v", got)
	}
	b, _ := os.ReadFile(st.path)
	if !strings.Contains(string(b), `"id": 1`) || !strings.Contains(string(b), `"source": "proj"`) {
		t.Errorf("file: %s", b)
	}
}
