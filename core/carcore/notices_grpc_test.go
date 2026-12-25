//go:build grpc

package carcore

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/notices"
	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	npb "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/notices"
)

// noticesStandIn: the car's notices as a test of her core has them.
type noticesStandIn struct {
	mu    sync.Mutex
	asked int
	got   []*npb.Notice
	back  []string
}

func (s *noticesStandIn) wire() notices.Wire {
	ok := &npb.NoticesAnswer{Reason: ivx.PluginReason_PluginReason_PLUGIN_OK}
	return notices.Wire{
		Now: func(context.Context) (*npb.NoticesState, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.asked++
			return &npb.NoticesState{Profile: "owner"}, nil
		},
		Publish: func(_ context.Context, n *npb.Notice) (*npb.NoticesAnswer, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.asked++
			s.got = append(s.got, n)
			return ok, nil
		},
		Withdraw: func(_ context.Context, producer, key string) (*npb.NoticesAnswer, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.asked++
			s.back = append(s.back, producer+" "+key)
			return ok, nil
		},
	}
}

func (s *noticesStandIn) seen() (got []*npb.Notice, back []string, asked int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*npb.Notice(nil), s.got...), append([]string(nil), s.back...), s.asked
}

// WITH THE CAR'S OPTION, WHAT HER VOICE DID NOT SAY GOES TO THE CAR'S NOTICES. Her mind is not reached (no key in this
// car); her core has a note of the machine she runs on and a question of hers: when their time is over each is a
// notice, the machine's public and urgent, the question private and under its key; the question taken back is
// withdrawn there by her name and its key; and her log says what was told and what was taken back. CONTROL: a car as
// it ships (the option off): the same notes, and the notices are asked nothing.
func TestWhatHerVoiceDidNotSayGoesToTheCarsNotices(t *testing.T) {
	for _, on := range []bool{true, false} {
		s := &noticesStandIn{}
		was := askNotices
		askNotices = s.wire
		ctx, cancel := context.WithCancel(context.Background())
		car, err := Open(ctx, Options{Home: homeWithNoKey(t), Grpc: "unix:" + socket(t), Notices: on})
		askNotices = was
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		car.K.View.Within = 50 * time.Millisecond // a note's time before her mind is asked for
		done := make(chan error, 1)
		go func() { done <- car.Run(ctx) }()
		end := func() {
			cancel()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Error("her core did not end in 10 s")
			}
		}
		car.K.View.Say("machine", "urgent", "The machine you run on is hot. Tell the people around.", "The machine I run on is too hot.")
		car.K.View.SayKey("security", "important+ask", "ask:7", "Before it goes, ask the person.", "May I send the note to Ana?")
		waitRows(t, "her log's rows of the two notes unsaid", 2, func() []map[string]any { return inLog(car, "view", "unsaid") })
		if !on {
			time.Sleep(300 * time.Millisecond)
			car.K.View.Withdraw("ask:7")
			time.Sleep(300 * time.Millisecond)
			if got, back, asked := s.seen(); asked != 0 || len(got) != 0 || len(back) != 0 || len(inLog(car, "sys", "notice_told")) != 0 {
				t.Errorf("CONTROL, the option off: the notices were asked %d times: %v %v", asked, got, back)
			}
			end()
			continue
		}
		waitRows(t, "her log's rows notice_told", 2, func() []map[string]any { return inLog(car, "sys", "notice_told") })
		got, _, _ := s.seen()
		if len(got) != 2 {
			t.Fatalf("the notices have %d of hers, want 2: %v", len(got), got)
		}
		byID := map[string]*npb.Notice{}
		var hot *npb.Notice
		for _, n := range got {
			byID[n.Id] = n
			if n.Id != "security/ask:7" {
				hot = n
			}
		}
		ask := byID["security/ask:7"]
		if ask == nil || ask.Key != "security/ask:7" || ask.Producer != "nina" || ask.Profile != "owner" || ask.Words != "May I send the note to Ana?" ||
			ask.Sensitivity != npb.NoticeSensitivity_NoticeSensitivity_NOTICE_PRIVATE || ask.Level != npb.NoticeLevel_NoticeLevel_NOTICE_IMPORTANT ||
			ask.LastsMs == 0 || ask.LastsMs > 120000 {
			t.Errorf("her question at the notices: %v", ask)
		}
		if hot == nil || hot.Words != "The machine I run on is too hot." || hot.Sensitivity != npb.NoticeSensitivity_NoticeSensitivity_NOTICE_PUBLIC ||
			hot.Level != npb.NoticeLevel_NoticeLevel_NOTICE_URGENT || hot.LastsMs == 0 || hot.LastsMs > 1800000 || hot.Key != hot.Id {
			t.Errorf("the machine's note at the notices: %v", hot)
		}
		car.K.View.Withdraw("ask:7")
		waitRows(t, "her log's row notice_gone", 1, func() []map[string]any { return inLog(car, "sys", "notice_gone") })
		if _, back, _ := s.seen(); len(back) != 1 || back[0] != "nina security/ask:7" {
			t.Errorf("taken back at the notices: %v", back)
		}
		for _, r := range inLog(car, "sys", "notice_told") {
			if r["words"] != nil {
				t.Errorf("her log's row of a notice told repeats its words: %v", r)
			}
		}
		end()
	}
}
