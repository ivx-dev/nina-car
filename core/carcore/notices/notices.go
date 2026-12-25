// Package notices hands what she had to tell and her voice did not say (nina-core's unsaid notes: a late outcome, a
// question of hers, an alert, when there is no voice or her mind is not reached) to the car's notices, the node of
// ivx-hmi's notices plugin (system.notices, IVX-INF 4.6), which presents them when the car's presenter asks.
//
// The shape, agreed with the notices' maker (25 December 2026): she is the producer "nina"; a note's id is its key
// there, so a newer note of one key replaces the older and a note taken back is withdrawn by it; its life is what is
// left of the note's own, never 0; it is private unless her core says that it is surely not; its words are the
// note's words for the person, and it has no title and no action. The profile is the one the notices have now.
//
// A NOTE IS TOLD ONCE OR NOT AT ALL. While the notices do not answer it is tried again, every Retry and not sooner
// (a note that comes meanwhile waits its turn: it would find them away too), and when its life is over before they
// did, it is dropped and her log says so: a note is never told after its life. What the notices refuse is not tried
// again.
//
// HER EARLIER LIFE'S QUESTIONS ARE TAKEN BACK AT HER START. The notices keep what she told when her core ends, and a
// note ends there by its own life: right for what she told (it was true, and it is the telling). Not for a question
// of hers: the question itself, and the deed that waited for its answer, ended with her core, and a person who
// reads it and says yes speaks to a core that holds nothing (seen with the real notices node, 25 December 2026: a
// question listed for up to two minutes after her core was killed). So before anything of her new life is told, she
// asks the notices what they list, and withdraws each notice of hers that is a question (its key: question). Every
// other is left to its life. Once in her life: a question she tells afterwards, under the same key too, is hers now
// and is never taken back by this.
//
// Nothing of a note's words is written to her log here: her core's row of the unsaid note has them.
package notices

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	theia "github.com/perotheia/theia/go"

	"github.com/nina-ai-dev/nina-core/core"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	pb "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/notices"
)

// Producer: who she is to the notices.
const Producer = "nina"

// The notices' node (ivx-hmi plugins/notices/system/notices/package.art; ivx's ledger of addresses).
const (
	noticesType     = 0xd0495301
	noticesInstance = 19
)

const (
	wait    = 700 * time.Millisecond // nobody there: no other sign than this deadline
	Retry   = 5 * time.Second        // while the notices do not answer
	Waiting = 8                      // how many wait for the notices at most: the oldest goes first
	maxLife = 24 * time.Hour         // the notices take no longer life
	maxID   = 47                     // bytes: the model's limits (msgs/system/notices/limits.go)
	maxSaid = 239
)

// Wire is how the notices are asked.
type Wire struct {
	Now      func(ctx context.Context) (*pb.NoticesState, error)
	Publish  func(ctx context.Context, n *pb.Notice) (*pb.NoticesAnswer, error)
	Withdraw func(ctx context.Context, producer, key string) (*pb.NoticesAnswer, error)
}

// AskNotices: the car's notices at their address, on this host's stack (theia.Peer, as the Vehicle Observer is asked).
func AskNotices() Wire {
	return wireAt(theia.Peer("notices", theia.Addr{Type: noticesType, Instance: noticesInstance}))
}

func wireAt(ref *theia.Ref) Wire {
	within := func(ctx context.Context) (context.Context, context.CancelFunc) { return context.WithTimeout(ctx, wait) }
	return Wire{
		Now: func(ctx context.Context) (*pb.NoticesState, error) {
			c, cancel := within(ctx)
			defer cancel()
			return theia.Call[*pb.NoticesState](c, ref, &pb.NoticesNow{})
		},
		Publish: func(ctx context.Context, n *pb.Notice) (*pb.NoticesAnswer, error) {
			c, cancel := within(ctx)
			defer cancel()
			return theia.Call[*pb.NoticesAnswer](c, ref, &pb.NoticePublish{Notice: n})
		},
		Withdraw: func(ctx context.Context, producer, key string) (*pb.NoticesAnswer, error) {
			c, cancel := within(ctx)
			defer cancel()
			return theia.Call[*pb.NoticesAnswer](c, ref, &pb.NoticeWithdraw{Producer: producer, Key: key})
		},
	}
}

// Publisher takes her core's unsaid notes (Told, Gone: core.Config.Unsaid, UnsaidGone) and hands them on (Run).
type Publisher struct {
	Wire  Wire
	Now   func() float64                         // her core's clock, in seconds; nil: the machine's
	Log   func(kind string, d map[string]any)    // her log's rows: notice_told, notice_gone, notice_lost; nil: none
	Retry time.Duration                          // 0: Retry
	After func(d time.Duration) <-chan time.Time // nil: time.After (a test's clock)

	mu    sync.Mutex
	jobs  []job
	told  map[string]float64 // what the notices took: id → until when it lives there
	wake  chan struct{}
	start sync.Once
	tried func() // a test's: after each try
}

type job struct {
	gone  bool
	note  core.UnsaidNote
	id    string
	until float64 // her clock: its life is over then
}

func (p *Publisher) init() {
	p.start.Do(func() { p.wake, p.told = make(chan struct{}, 1), map[string]float64{} })
}

func (p *Publisher) now() float64 {
	if p.Now != nil {
		return p.Now()
	}
	return float64(time.Now().UnixNano()) / 1e9
}

func (p *Publisher) log(kind string, d map[string]any) {
	if p.Log != nil {
		p.Log(kind, d)
	}
}

// ID: a note's id and key in the notices: her core's, and when that is longer than the notices take, its beginning
// and a number of the whole (the same for the same id, so a take-back finds it).
func ID(id string) string {
	if len(id) <= maxID {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	head := id[:maxID-17]
	for !utf8.ValidString(head) {
		head = head[:len(head)-1]
	}
	return head + "~" + hex.EncodeToString(sum[:8])
}

// question: a note's id is a question's: her core keys a held deed's question "ask:" and its deed (nina-core
// core/confirm.go askKey), and a note's id is its maker and its key (core/unsaid.go: domain "/" key). A long id is cut
// at its end (ID), so its beginning still says it.
func question(id string) bool {
	_, key, ok := strings.Cut(id, "/")
	return ok && strings.HasPrefix(key, "ask:")
}

// sweep: her earlier life's questions, still listed, are withdrawn. → done: the notices answered, and each was taken
// back (or there was none); not done: they did not answer, it is tried again before anything is told.
func (p *Publisher) sweep(ctx context.Context) (done bool) {
	state, err := p.Wire.Now(ctx)
	if err != nil {
		return false
	}
	for _, n := range state.GetNotices() {
		if n.GetProducer() != Producer || !question(n.GetKey()) {
			continue
		}
		a, err := p.Wire.Withdraw(ctx, Producer, n.GetKey())
		if err != nil {
			return false
		}
		p.log("notice_gone", map[string]any{"id": n.GetKey(), "reason": reason(a.GetReason()), "why": "a question of her earlier life: it ended with her core"})
	}
	return true
}

// expire: what waits and whose life is over is dropped, and her log says so (while nothing can be handed on).
func (p *Publisher) expire() {
	now := p.now()
	p.mu.Lock()
	var lost []job
	kept := p.jobs[:0]
	for _, j := range p.jobs {
		switch {
		case j.until > now:
			kept = append(kept, j)
		case !j.gone:
			lost = append(lost, j)
		}
	}
	p.jobs = kept
	p.mu.Unlock()
	for _, j := range lost {
		p.log("notice_lost", map[string]any{"id": j.id, "why": "its life was over before the notices answered"})
	}
}

// said: the words as the notices take them: whole, or cut at a letter with a mark that there was more.
func said(words string) string {
	words = strings.TrimSpace(words)
	if len(words) <= maxSaid {
		return words
	}
	cut := words[:maxSaid-len("…")]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut + "…"
}

func level(l string) pb.NoticeLevel {
	l, _, _ = strings.Cut(strings.TrimSpace(l), "+") // "important+ask": what follows is her voice's matter
	switch l {
	case "urgent":
		return pb.NoticeLevel_NoticeLevel_NOTICE_URGENT
	case "important":
		return pb.NoticeLevel_NoticeLevel_NOTICE_IMPORTANT
	}
	return pb.NoticeLevel_NoticeLevel_NOTICE_INFO
}

// Told: her core has a note that her voice did not say. It waits here for the notices; a newer one under its id
// takes the older one's place; more than Waiting, and the oldest is dropped (her log says so).
func (p *Publisher) Told(n core.UnsaidNote) {
	p.init()
	j := job{note: n, id: ID(n.ID), until: n.At + float64(n.LastsMs)/1000}
	p.mu.Lock()
	replaced := false
	for i := range p.jobs {
		if !p.jobs[i].gone && p.jobs[i].id == j.id {
			p.jobs[i], replaced = j, true
		}
	}
	var lost []job
	if !replaced {
		p.jobs = append(p.jobs, j)
		for over := len(p.jobs) - Waiting; over > 0; over-- {
			lost = append(lost, p.jobs[0])
			p.jobs = p.jobs[1:]
		}
	}
	p.mu.Unlock()
	for _, l := range lost {
		if !l.gone {
			p.log("notice_lost", map[string]any{"id": l.id, "why": "too many wait for the notices"})
		}
	}
	p.poke()
}

// Gone: her core took a note back (its question was answered or lapsed). One that still waits here is told to nobody;
// one the notices took is withdrawn there.
func (p *Publisher) Gone(n core.UnsaidNote) {
	p.init()
	id := ID(n.ID)
	p.mu.Lock()
	kept := p.jobs[:0]
	for _, j := range p.jobs {
		if j.gone || j.id != id {
			kept = append(kept, j)
		}
	}
	p.jobs = kept
	until, there := p.told[id]
	if there {
		delete(p.told, id)
		p.jobs = append(p.jobs, job{gone: true, note: n, id: id, until: until})
	}
	p.mu.Unlock()
	p.poke()
}

func (p *Publisher) poke() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Run hands on what waits, in its order, until ctx ends.
func (p *Publisher) Run(ctx context.Context) {
	p.init()
	retry := p.Retry
	if retry <= 0 {
		retry = Retry
	}
	after := p.After
	if after == nil {
		after = time.After
	}
	swept := false // her earlier life's questions are taken back, before anything of this one is told
	for {
		if !swept {
			swept = p.sweep(ctx)
			if p.tried != nil {
				p.tried()
			}
			if !swept {
				p.expire()
				select {
				case <-ctx.Done():
					return
				case <-after(retry):
				}
				continue
			}
		}
		p.mu.Lock()
		var j job
		have := len(p.jobs) > 0
		if have {
			j = p.jobs[0]
		}
		p.mu.Unlock()
		if !have {
			select {
			case <-ctx.Done():
				return
			case <-p.wake:
			}
			continue
		}
		again := p.hand(ctx, j)
		if p.tried != nil {
			p.tried()
		}
		if !again {
			p.mu.Lock()
			if len(p.jobs) > 0 && p.jobs[0] == j { // not replaced and not taken back meanwhile
				p.jobs = p.jobs[1:]
			}
			p.mu.Unlock()
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-after(retry):
		}
	}
}

// hand tries one. → again: the notices did not answer, and it is still worth trying.
func (p *Publisher) hand(ctx context.Context, j job) (again bool) {
	left := time.Duration((j.until - p.now()) * float64(time.Second))
	if left <= 0 {
		if !j.gone { // a take-back whose note's life is over: the notices dropped it themselves
			p.log("notice_lost", map[string]any{"id": j.id, "why": "its life was over before the notices answered"})
		}
		return false
	}
	if j.gone {
		a, err := p.Wire.Withdraw(ctx, Producer, j.id)
		if err != nil {
			return ctx.Err() == nil
		}
		p.log("notice_gone", map[string]any{"id": j.id, "reason": reason(a.GetReason())})
		return false
	}
	state, err := p.Wire.Now(ctx)
	if err != nil {
		return ctx.Err() == nil
	}
	sens := pb.NoticeSensitivity_NoticeSensitivity_NOTICE_PRIVATE
	if !j.note.Private {
		sens = pb.NoticeSensitivity_NoticeSensitivity_NOTICE_PUBLIC
	}
	n := &pb.Notice{Id: j.id, Producer: Producer, Key: j.id, Profile: state.GetProfile(), LastsMs: uint32(min(left, maxLife).Milliseconds()),
		Level: level(j.note.Level), Kind: pb.NoticeKind_NoticeKind_NOTICE_PLAIN, Sensitivity: sens, Words: said(j.note.Words)}
	a, err := p.Wire.Publish(ctx, n)
	if err != nil {
		return ctx.Err() == nil
	}
	d := map[string]any{"id": j.id, "level": n.Level.String(), "private": j.note.Private, "lasts_ms": n.LastsMs, "profile": n.Profile}
	if a.GetReason() != ivx.PluginReason_PluginReason_PLUGIN_OK {
		d["why"] = "the notices did not take it: " + reason(a.GetReason())
		p.log("notice_lost", d)
		return false
	}
	p.mu.Lock()
	for id, until := range p.told { // those whose life is over are the notices' no more
		if until <= p.now() {
			delete(p.told, id)
		}
	}
	p.told[j.id] = j.until
	waits, newer := len(p.jobs) > 0 && p.jobs[0] == j, false
	for _, o := range p.jobs {
		newer = newer || !o.gone && o.id == j.id && o != j
	}
	if !waits && !newer { // taken back while it was on its way: withdrawn at once
		delete(p.told, j.id)
		p.jobs = append(p.jobs, job{gone: true, note: j.note, id: j.id, until: j.until})
	}
	p.mu.Unlock()
	p.log("notice_told", d)
	return false
}

func reason(r ivx.PluginReason) string {
	return strings.TrimPrefix(r.String(), "PluginReason_")
}
