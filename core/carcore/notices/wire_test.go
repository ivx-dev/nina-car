package notices

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	theia "github.com/perotheia/theia/go"
	"golang.org/x/sys/unix"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	pb "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/notices"
)

// ON THE WIRE, with a real node at the notices' type: nobody there, each question ends in time with an error; a node
// there, it is asked for its profile, a notice reaches it whole (every field as it was given), and a take-back reaches
// it with her name and the key. The three questions are three operations of one interface, told apart by what is asked.
func TestTheNoticesAreAskedOnTheWire(t *testing.T) {
	fd, err := unix.Socket(unix.AF_TIPC, unix.SOCK_RDM, 0)
	if err != nil {
		t.Skipf("no TIPC here (modprobe tipc): %v", err)
	}
	unix.Close(fd)
	at := theia.Addr{Type: noticesType, Instance: 9300 + uint32(os.Getpid()%400)*20}
	w := wireAt(theia.NewRef("notices", at))
	began := time.Now()
	if _, err := w.Now(context.Background()); err == nil || time.Since(began) > 3*wait {
		t.Fatalf("nobody at its address: %v after %v, want an error within the wait", err, time.Since(began))
	}
	if _, err := w.Publish(context.Background(), &pb.Notice{Id: "a"}); err == nil {
		t.Fatal("nobody at its address, and a notice was taken")
	}

	var mu sync.Mutex
	var got []*pb.Notice
	var back []*pb.NoticeWithdraw
	p := theia.NewProcess("notices_standin")
	n := p.Node("notices", at)
	theia.OnCall(n, func(*pb.NoticesNow) (*pb.NoticesState, error) { return &pb.NoticesState{Profile: "owner"}, nil })
	theia.OnCall(n, func(m *pb.NoticePublish) (*pb.NoticesAnswer, error) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, m.GetNotice())
		return &pb.NoticesAnswer{Reason: ivx.PluginReason_PluginReason_PLUGIN_OK, State: &pb.NoticesState{Profile: "owner"}}, nil
	})
	theia.OnCall(n, func(m *pb.NoticeWithdraw) (*pb.NoticesAnswer, error) {
		mu.Lock()
		defer mu.Unlock()
		back = append(back, m)
		return &pb.NoticesAnswer{Reason: ivx.PluginReason_PluginReason_PLUGIN_NO_SUCH}, nil
	})
	up := make(chan bool)
	n.OnInit(func() error { close(up); return nil })
	done := make(chan int, 1)
	go func() { done <- p.Run() }()
	select {
	case <-up:
	case <-time.After(10 * time.Second):
		t.Fatal("the stand-in did not start")
	}
	defer func() { p.Stop(); <-done }()

	if s, err := w.Now(context.Background()); err != nil || s.GetProfile() != "owner" {
		t.Fatalf("its profile: %v %v", s, err)
	}
	sent := &pb.Notice{Id: "security/ask:7", Producer: Producer, Key: "security/ask:7", Profile: "owner", LastsMs: 120000,
		Level: pb.NoticeLevel_NoticeLevel_NOTICE_IMPORTANT, Kind: pb.NoticeKind_NoticeKind_NOTICE_PLAIN,
		Sensitivity: pb.NoticeSensitivity_NoticeSensitivity_NOTICE_PRIVATE, Words: "May I send the note to Ana?"}
	a, err := w.Publish(context.Background(), sent)
	if err != nil || a.GetReason() != ivx.PluginReason_PluginReason_PLUGIN_OK {
		t.Fatalf("a notice published: %v %v", a, err)
	}
	b, err := w.Withdraw(context.Background(), Producer, "security/ask:7")
	if err != nil || b.GetReason() != ivx.PluginReason_PluginReason_PLUGIN_NO_SUCH {
		t.Fatalf("a take-back: %v %v; want the stand-in's own answer", b, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0].Id != sent.Id || got[0].Producer != "nina" || got[0].Key != sent.Key || got[0].Profile != "owner" || got[0].LastsMs != 120000 ||
		got[0].Level != sent.Level || got[0].Kind != sent.Kind || got[0].Sensitivity != sent.Sensitivity || got[0].Words != sent.Words {
		t.Errorf("the notice at the node: %v", got)
	}
	if len(back) != 1 || back[0].Producer != "nina" || back[0].Key != "security/ask:7" {
		t.Errorf("the take-back at the node: %v", back)
	}
}
