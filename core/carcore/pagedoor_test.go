package carcore

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// HER PAGES' OWN DOOR (a desktop's Nina Qt, no IVI Core): her settings page answered and told at the door as IVI Core
// has it, by the same answers (the car's three lists hold there too), and a page that is not hers here is named so.
func TestWithNoIVICoreHerSettingsPageIsAnsweredAtHerOwnDoor(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sock := filepath.Join(t.TempDir(), "pages.sock")
	door := newPageDoor()
	if _, err := door.serve(ctx, "unix:"+sock); err != nil {
		t.Fatal(err)
	}
	a := &asked{status: 200, out: `{"facts":{"settings":{"dnd":{"on":false}}}}`}
	evs := make(chan map[string]any, 4)
	serveSettings(ctx, nil, door, a.call, func() (<-chan map[string]any, func()) { return evs, func() {} }, func(string, map[string]any) {})

	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	of := func(plugin string) context.Context {
		c, done := context.WithTimeout(metadata.AppendToOutgoingContext(ctx, "plugin", plugin), 5*time.Second)
		t.Cleanup(done)
		return c
	}
	call := func(plugin, path, body string) (*np.PageAnswer, error) {
		out := &np.PageAnswer{}
		err := cc.Invoke(of(plugin), "/"+doorService+"/Call", &np.PageCall{Path: path, Body: []byte(body)}, out, grpc.WaitForReady(true))
		return out, err
	}

	// what a car has: answered by her panel, as the page sent it
	ans, err := call("16", "/api/do", `{"action":"dnd","arg":"on"}`)
	if err != nil || ans.Status != 200 {
		t.Fatalf("dnd on: %v %+v", err, ans)
	}
	if len(a.calls) != 1 || a.calls[0][1] != "/api/do" || a.calls[0][2] != `{"action":"dnd","arg":"on"}` {
		t.Fatalf("her panel was asked %v", a.calls)
	}
	// what a car has not: 404 in her panel's form, and her panel not asked
	if ans, err = call("16", "/api/guest", `{"scope":"all"}`); err != nil || ans.Status != 404 || errorOf(t, ans.Body) != "not in the car" {
		t.Fatalf("guest: %v %+v", err, ans)
	}
	if len(a.calls) != 1 {
		t.Fatalf("her panel was asked what a car has not: %v", a.calls)
	}
	// a page that is not hers here, and one not named
	if _, err = call("99", "/api/state", ""); status.Code(err) != codes.NotFound {
		t.Fatalf("page 99: %v", err)
	}
	if err = cc.Invoke(ctx, "/"+doorService+"/Call", &np.PageCall{Path: "/api/state"}, &np.PageAnswer{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("no plugin named: %v", err)
	}

	// what her panel tells its pages: told at the door, numbered, as the page reads it
	s, err := cc.NewStream(of("16"), &grpc.StreamDesc{ServerStreams: true}, "/"+doorService+"/Events")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SendMsg(&np.PageNow{}); err != nil {
		t.Fatal(err)
	}
	s.CloseSend()
	time.Sleep(200 * time.Millisecond) // the door has the listener before the event comes
	evs <- map[string]any{"ev": "settings", "dnd": map[string]any{"on": true}}
	got := &np.PageEvent{}
	if err := s.RecvMsg(got); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if got.Plugin != settingsPageID || got.Number != 1 || got.Name != "ev" || json.Unmarshal(got.Body, &body) != nil || body["ev"] != "settings" {
		t.Fatalf("told %+v %s", got, got.Body)
	}
}
