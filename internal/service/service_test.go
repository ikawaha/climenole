package service

import (
	"context"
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
