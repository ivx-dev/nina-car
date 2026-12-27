package carcore

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// Her pages' own door, where no IVI Core asks for them (a desktop's Nina Qt; the owner, 24 December 2026: Nina in
// isolation on a desktop, her own cards as pages by a local door): the same answers as her page nodes give IVI Core,
// on a gRPC socket of its own (-pages). The messages are the pages' model's (system.nina_page): what a page asks comes
// as it is, its path and its JSON, and what her panel tells its pages goes out as it is. The page is named by the
// call's metadata "plugin", its id in the ledger (settings 16). Nothing here reads what a page asks or is told.
//
//   /nina.car.pages.v1.Pages/Call    PageCall -> PageAnswer
//   /nina.car.pages.v1.Pages/Events  PageNow -> stream of PageEvent (from the call on; a page that missed one reads)
//
// A page with a state of its own (the Agenda's list) has it told on the same stream, as IVI Core gives it to the
// page (its plugin's map: ivx.told's state): an event named "state" whose body is that JSON, first when the stream
// begins and again at each change. Her settings page has none.
//
// A desktop's door only: the car's pages come to her by Theia (settingspage.go).

const doorService = "nina.car.pages.v1.Pages"

type pageDoor struct {
	mu    sync.Mutex
	pages map[uint32]*doorPage
	srv   *grpc.Server
	// group: a car's door (Options.PagesGroup): its socket 0660 in this group; "": its owner's alone, 0600
	group string
}

type doorPage struct {
	id    uint32
	call  func(ctx context.Context, path string, body []byte) (uint32, []byte)
	state func() []byte // the page's state as IVI Core maps it; nil: none
	mu    sync.Mutex
	subs  map[chan *np.PageEvent]struct{}
}

func newPageDoor() *pageDoor { return &pageDoor{pages: map[uint32]*doorPage{}} }

// add: a page by its id, answered by call; its events are told by tell.
func (d *pageDoor) add(id uint32, call func(ctx context.Context, path string, body []byte) (uint32, []byte)) *doorPage {
	return d.addState(id, call, nil)
}

// addState: a page with a state of its own (state: its JSON as IVI Core gives it to the page); a change is told by
// tellState.
func (d *pageDoor) addState(id uint32, call func(ctx context.Context, path string, body []byte) (uint32, []byte), state func() []byte) *doorPage {
	p := &doorPage{id: id, call: call, state: state, subs: map[chan *np.PageEvent]struct{}{}}
	d.mu.Lock()
	d.pages[id] = p
	d.mu.Unlock()
	return p
}

// tell: an event to whoever listens now; one who is behind loses it (and reads, as a page that sees the gap does).
func (p *doorPage) tell(e *np.PageEvent) {
	if p == nil || e == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for c := range p.subs {
		select {
		case c <- e:
		default:
		}
	}
}

// tellState: the page's state changed: its JSON to whoever listens (stateWord).
func (p *doorPage) tellState(body []byte) {
	if p == nil {
		return
	}
	p.tell(&np.PageEvent{Plugin: p.id, Name: stateWord, Body: body})
}

// stateWord: the name of the event that carries a page's state.
const stateWord = "state"

func (d *pageDoor) page(ctx context.Context) (*doorPage, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	v := md.Get("plugin")
	if len(v) != 1 {
		return nil, status.Error(codes.InvalidArgument, "the page's plugin is named by the metadata \"plugin\"")
	}
	id, err := strconv.ParseUint(v[0], 10, 32)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "plugin %q is not a number", v[0])
	}
	d.mu.Lock()
	p := d.pages[uint32(id)]
	d.mu.Unlock()
	if p == nil {
		return nil, status.Errorf(codes.NotFound, "no page %d of hers here", id)
	}
	return p, nil
}

func (d *pageDoor) desc() *grpc.ServiceDesc {
	return &grpc.ServiceDesc{
		ServiceName: doorService,
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{MethodName: "Call", Handler: func(_ any, ctx context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
			in := &np.PageCall{}
			if err := dec(in); err != nil {
				return nil, err
			}
			p, err := d.page(ctx)
			if err != nil {
				return nil, err
			}
			ctx, cancel := context.WithTimeout(ctx, pageCallWait)
			defer cancel()
			st, body := p.call(ctx, in.Path, in.Body)
			return &np.PageAnswer{Status: st, Body: body}, nil
		}}},
		Streams: []grpc.StreamDesc{{StreamName: "Events", ServerStreams: true, Handler: func(_ any, s grpc.ServerStream) error {
			if err := s.RecvMsg(&np.PageNow{}); err != nil {
				return err
			}
			p, err := d.page(s.Context())
			if err != nil {
				return err
			}
			c := make(chan *np.PageEvent, 64)
			p.mu.Lock()
			p.subs[c] = struct{}{}
			p.mu.Unlock()
			defer func() { p.mu.Lock(); delete(p.subs, c); p.mu.Unlock() }()
			if p.state != nil { // its state as it is now, after the listener is in: a change meanwhile comes after
				if err := s.SendMsg(&np.PageEvent{Plugin: p.id, Name: stateWord, Body: p.state()}); err != nil {
					return err
				}
			}
			for {
				select {
				case <-s.Context().Done():
					return nil
				case e := <-c:
					if err := s.SendMsg(e); err != nil {
						return err
					}
				}
			}
		}}},
	}
}

// serve: the door at addr until ctx ends. A socket of this machine only ("unix:/path"), its owner's alone: a port
// would be open to whoever reaches it, and nothing here asks who calls. It is its owner's from its first moment: made
// in a folder of the owner's alone (0700), made 0600, and only then put at its path. A car's door (group): made 0660 in
// that group, also before it is put at its path; a group she is not in refuses the door.
func (d *pageDoor) serve(ctx context.Context, addr string) (net.Listener, error) {
	path, ok := strings.CutPrefix(addr, "unix:")
	if !ok || path == "" {
		return nil, fmt.Errorf("carcore: her pages' door at %q: a socket of this machine only (unix:/path)", addr)
	}
	_ = os.Remove(path)
	dir, err := os.MkdirTemp(filepath.Dir(path), ".pages-")
	if err != nil {
		return nil, fmt.Errorf("carcore: her pages' door at %s: %w", addr, err)
	}
	defer os.RemoveAll(dir)
	made := filepath.Join(dir, "s")
	l, err := net.Listen("unix", made)
	if err != nil {
		return nil, fmt.Errorf("carcore: her pages' door at %s: %w", addr, err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	mode := os.FileMode(0o600)
	if d.group != "" {
		g, err := user.LookupGroup(d.group)
		if err != nil {
			l.Close()
			return nil, fmt.Errorf("carcore: her pages' door's group %q: %w", d.group, err)
		}
		gid, _ := strconv.Atoi(g.Gid)
		if err := os.Chown(made, -1, gid); err != nil {
			l.Close()
			return nil, fmt.Errorf("carcore: her pages' door's group %q: %w", d.group, err)
		}
		mode = 0o660
	}
	if err := os.Chmod(made, mode); err != nil {
		l.Close()
		return nil, err
	}
	if err := os.Rename(made, path); err != nil {
		l.Close()
		return nil, fmt.Errorf("carcore: her pages' door at %s: %w", addr, err)
	}
	d.srv = grpc.NewServer()
	d.srv.RegisterService(d.desc(), d)
	go d.srv.Serve(l)
	go func() { <-ctx.Done(); d.srv.Stop(); _ = os.Remove(path) }()
	return l, nil
}

// doorStart: a page's start where no IVI Core numbers it (Agent.Start's role): its events' numbers begin again with it.
func doorStart() string { return strconv.FormatInt(time.Now().UnixNano(), 36) }
