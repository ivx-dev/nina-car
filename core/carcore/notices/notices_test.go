package notices

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/nina-ai-dev/nina-core/core"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	pb "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/notices"
)

// standIn: the notices as a test has them: what was published and withdrawn, in order; down: they do not answer.
type standIn struct {
	mu      sync.Mutex
	down    bool
	refuse  ivx.PluginReason // not 0: what a Publish is answered with
	profile string
	calls   []string
	notices []*pb.Notice
	hold    chan struct{} // not nil: a Publish waits for it before it answers
	rows    []string      // her log's rows
	clock   float64
	retry   chan time.Time
	waits   int // how many times the publisher came to wait for its next try
	signals int // how many times the test said that the retry's time had come
	tries   int // how many tries are over
}

func (s *standIn) wire() Wire {
	gone := errors.New("nobody there")
	return Wire{
		Now: func(context.Context) (*pb.NoticesState, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.down {
				return nil, gone
			}
			return &pb.NoticesState{Profile: s.profile}, nil
		},
		Publish: func(_ context.Context, n *pb.Notice) (*pb.NoticesAnswer, error) {
			s.mu.Lock()
			hold := s.hold
			s.mu.Unlock()
			if hold != nil {
				<-hold
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.down {
				return nil, gone
			}
			if s.refuse != 0 {
				s.calls = append(s.calls, "refused "+n.Id)
				return &pb.NoticesAnswer{Reason: s.refuse}, nil
			}
			s.calls, s.notices = append(s.calls, "publish "+n.Id), append(s.notices, n)
			return &pb.NoticesAnswer{Reason: ivx.PluginReason_PluginReason_PLUGIN_OK}, nil
		},
		Withdraw: func(_ context.Context, producer, key string) (*pb.NoticesAnswer, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.down {
				return nil, gone
			}
			s.calls = append(s.calls, "withdraw "+producer+" "+key)
			return &pb.NoticesAnswer{Reason: ivx.PluginReason_PluginReason_PLUGIN_OK}, nil
		},
	}
}

// got: the i-th notice published; count: how many.
func (s *standIn) got(i int) *pb.Notice {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.notices[i]
}

func (s *standIn) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.notices)
}

func (s *standIn) said() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.calls, "; ")
}

func (s *standIn) logged() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.rows, "; ")
}

// waiting: the publisher waits for the retry's time: the notices did not answer its last try, and none is on its way.
func (s *standIn) waiting(t *testing.T) {
	t.Helper()
	eventually(t, "the publisher waits to try again", func() (w bool) { s.set(func() { w = s.waits > s.signals }); return w })
}

func (s *standIn) set(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

// running: a publisher on the stand-in, its clock at 1000 s and its retry by the test's hand (again).
func running(t *testing.T) (*standIn, *Publisher, func()) {
	t.Helper()
	s := &standIn{profile: "owner", clock: 1000, retry: make(chan time.Time)}
	p := &Publisher{Wire: s.wire(),
		Now: func() float64 { s.mu.Lock(); defer s.mu.Unlock(); return s.clock },
		Log: func(kind string, d map[string]any) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.rows = append(s.rows, fmt.Sprintf("%s %v %v", kind, d["id"], d["why"]))
		},
		After: func(time.Duration) <-chan time.Time { s.set(func() { s.waits++ }); return s.retry }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	p.tried = func() { s.set(func() { s.tries++ }) }
	// again: the retry's time has come. It waits until the publisher waits (no try on its way), says so, and is back
	// when the try that follows is over.
	again := func() {
		t.Helper()
		s.waiting(t)
		var was int
		s.set(func() { was = s.tries })
		select {
		case s.retry <- time.Time{}:
			s.set(func() { s.signals++ })
		case <-time.After(2 * time.Second):
			t.Fatalf("the publisher does not wait to try again: asked %q, her log %q", s.said(), s.logged())
		}
		eventually(t, "the try over", func() (over bool) { s.set(func() { over = s.tries > was }); return over })
	}
	return s, p, again
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s: not in 2 s", what)
}

// quiet: nothing more is asked of the notices for a while.
func quiet(t *testing.T, s *standIn, want string) {
	t.Helper()
	time.Sleep(150 * time.Millisecond)
	if got := s.said(); got != want {
		t.Errorf("the notices were asked: %q; want %q", got, want)
	}
}

func note(id string, private bool) core.UnsaidNote {
	return core.UnsaidNote{ID: id, Domain: "home", Level: "important+ask", Words: "What you asked earlier is done.", At: 1000, LastsMs: 60000, Private: private}
}

// A NOTE IS TOLD ONCE, AS IT IS: her id as id and key, she as the producer, the profile the notices have now, what is
// left of its life, its level without what follows the "+", plain, private as her core says, its words, no title and
// no action. A second one that her core says is public is told public. And nothing is told twice.
func TestANoteIsToldOnceAsItIs(t *testing.T) {
	s, p, _ := running(t)
	s.set(func() { s.clock = 1010 }) // ten of its sixty seconds are over
	p.Told(note("home/7", true))
	eventually(t, "the note published", func() bool { return s.said() == "publish home/7" })
	n := s.got(0)
	if n.Id != "home/7" || n.Key != "home/7" || n.Producer != "nina" || n.Profile != "owner" || n.LastsMs != 50000 ||
		n.Level != pb.NoticeLevel_NoticeLevel_NOTICE_IMPORTANT || n.Kind != pb.NoticeKind_NoticeKind_NOTICE_PLAIN ||
		n.Sensitivity != pb.NoticeSensitivity_NoticeSensitivity_NOTICE_PRIVATE || n.Words != "What you asked earlier is done." || n.Title != "" || len(n.Actions) != 0 {
		t.Errorf("the notice: %v", n)
	}
	quiet(t, s, "publish home/7")
	open := note("machine/8", false)
	open.Level = "urgent"
	p.Told(open)
	eventually(t, "the second published", func() bool { return s.count() == 2 })
	if n := s.got(1); n.Sensitivity != pb.NoticeSensitivity_NoticeSensitivity_NOTICE_PUBLIC || n.Level != pb.NoticeLevel_NoticeLevel_NOTICE_URGENT {
		t.Errorf("a note her core says is public, and urgent: %v", n)
	}
	quiet(t, s, "publish home/7; publish machine/8")
	if got := s.logged(); got != "notice_told home/7 <nil>; notice_told machine/8 <nil>" {
		t.Errorf("her log: %q", got)
	}
}

// WHILE THE NOTICES DO NOT ANSWER IT IS TRIED AGAIN, AND TOLD ONCE WHEN THEY DO, with what is then left of its life.
// NEVER AFTER ITS LIFE: the notices away until it is over, the note is dropped, her log says so, and when they are
// back nothing is published.
func TestANoteIsTriedAgainAndNeverToldAfterItsLife(t *testing.T) {
	s, p, again := running(t)
	s.set(func() { s.down = true })
	p.Told(note("home/7", true))
	again()
	again()
	if got := s.said(); got != "" {
		t.Fatalf("the notices are away and were told: %q", got)
	}
	s.waiting(t)
	s.set(func() { s.down, s.clock = false, 1040 })
	again()
	eventually(t, "the note published when they are back", func() bool { return s.said() == "publish home/7" })
	if n := s.got(0); n.LastsMs != 20000 {
		t.Errorf("published with %d ms of life, want the 20000 left", n.LastsMs)
	}
	quiet(t, s, "publish home/7")

	s.set(func() { s.down = true })
	late := note("home/9", true)
	late.At = 1040
	p.Told(late) // lives until 1100
	again()
	s.waiting(t)
	s.set(func() { s.down, s.clock = false, 1100 }) // they are back at the very moment its life is over
	again()
	eventually(t, "her log says that it was lost", func() bool { return strings.Contains(s.logged(), "notice_lost home/9 its life was over") })
	quiet(t, s, "publish home/7")
}

// TAKEN BACK. Before the notices had it: told to nobody, and nothing is withdrawn. After: withdrawn there by her name
// and its key, once. A note nobody published: nothing. And one taken back while it was on its way is withdrawn as soon
// as it arrived.
func TestANoteTakenBack(t *testing.T) {
	s, p, again := running(t)
	s.set(func() { s.down = true })
	p.Told(note("security/ask:1", true))
	again()
	s.waiting(t)
	p.Gone(note("security/ask:1", true))
	s.set(func() { s.down = false })
	p.Told(note("security/ask:2", true))
	again()
	eventually(t, "the second published", func() bool { return s.said() == "publish security/ask:2" })
	p.Gone(note("security/ask:2", true))
	eventually(t, "the second withdrawn", func() bool { return s.said() == "publish security/ask:2; withdraw nina security/ask:2" })
	p.Gone(note("security/ask:2", true)) // CONTROL: a second time
	p.Gone(note("security/ask:3", true)) // CONTROL: one nobody published
	quiet(t, s, "publish security/ask:2; withdraw nina security/ask:2")

	hold := make(chan struct{})
	s.set(func() { s.hold = hold })
	p.Told(note("security/ask:4", true))
	time.Sleep(50 * time.Millisecond) // it is on its way
	p.Gone(note("security/ask:4", true))
	s.set(func() { s.hold = nil })
	close(hold)
	eventually(t, "withdrawn as soon as it arrived", func() bool {
		return strings.HasSuffix(s.said(), "publish security/ask:4; withdraw nina security/ask:4")
	})
}

// A NEWER NOTE UNDER AN ID TAKES THE OLDER ONE'S PLACE while it waits: one is published, with the newer words. WHAT
// THE NOTICES REFUSE IS NOT TRIED AGAIN, and her log says why. MORE THAN EIGHT WAITING: the oldest is dropped.
func TestWhatWaitsForTheNotices(t *testing.T) {
	s, p, again := running(t)
	s.set(func() { s.down = true })
	p.Told(note("security/ask:1", true))
	newer := note("security/ask:1", true)
	newer.Words = "May I send it now?"
	s.waiting(t)
	p.Told(newer) // it takes the older one's place, and waits for the retry's time as that one did
	s.set(func() { s.down = false })
	again()
	eventually(t, "one published", func() bool { return s.said() == "publish security/ask:1" })
	if s.got(0).Words != "May I send it now?" {
		t.Errorf("published with the older words: %q", s.got(0).Words)
	}
	quiet(t, s, "publish security/ask:1")

	s.set(func() { s.refuse = ivx.PluginReason_PluginReason_PLUGIN_INVALID })
	p.Told(note("home/2", true))
	eventually(t, "her log says that it was refused", func() bool {
		return strings.Contains(s.logged(), "notice_lost home/2 the notices did not take it: PLUGIN_INVALID")
	})
	quiet(t, s, "publish security/ask:1; refused home/2")

	s.set(func() { s.refuse, s.down, s.calls = 0, true, nil })
	for i := 10; i < 10+Waiting+2; i++ {
		p.Told(note(fmt.Sprintf("home/%d", i), true))
	}
	eventually(t, "the two oldest dropped", func() bool {
		return strings.Contains(s.logged(), "notice_lost home/10 too many") && strings.Contains(s.logged(), "notice_lost home/11 too many")
	})
	s.waiting(t)
	s.set(func() { s.down = false })
	again()
	eventually(t, "the eight newest published", func() bool { return len(strings.Split(s.said(), "; ")) == Waiting })
	if got := s.said(); !strings.HasPrefix(got, "publish home/12; publish home/13") || !strings.HasSuffix(got, "publish home/19") {
		t.Errorf("published: %q; want home/12 to home/19 in their order", got)
	}
}

// WHAT THE NOTICES TAKE: an id of 47 bytes at most, the same for the same id of hers and different for another; words
// of 239 bytes at most, cut at a letter. What fits is not changed.
func TestAnIdAndWordsAsTheNoticesTakeThem(t *testing.T) {
	long := "security/ask:" + strings.Repeat("idea-begin,heating-", 5)
	a, b := ID(long), ID(long+"x")
	if len(a) > 47 || a != ID(long) || a == b || !strings.HasPrefix(a, "security/ask:idea-begin") {
		t.Errorf("a long id: %q (%d bytes) and %q", a, len(a), b)
	}
	if ID("home/7") != "home/7" || ID(strings.Repeat("a", 47)) != strings.Repeat("a", 47) {
		t.Error("an id that fits was changed")
	}
	if one := ID(strings.Repeat("a", 48)); len(one) > 47 || one == strings.Repeat("a", 48) { // one byte more than fits
		t.Errorf("an id of 48 bytes: %q (%d bytes)", one, len(one))
	}
	words := strings.Repeat("Übung macht den Meister. ", 20) // two bytes in its first letter
	cut := said(words)
	if len(cut) > 239 || !utf8.ValidString(cut) || !strings.HasSuffix(cut, "…") || !strings.HasPrefix(words, strings.TrimSuffix(cut, "…")) {
		t.Errorf("long words: %q (%d bytes)", cut, len(cut))
	}
	for at := 230; at < 245; at++ { // wherever the cut falls among letters of two bytes
		if c := said(strings.Repeat("a", at%7) + strings.Repeat("é", 200)); len(c) > 239 || !utf8.ValidString(c) {
			t.Errorf("cut inside a letter: %d bytes, valid %v", len(c), utf8.ValidString(c))
		}
	}
	if said("  It is done.  ") != "It is done." || said(strings.Repeat("a", 239)) != strings.Repeat("a", 239) {
		t.Error("words that fit were changed")
	}
}
