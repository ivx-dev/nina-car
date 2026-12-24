package carcore

// Her events' file with a bound (ivx-controller's orders for her core: "the log's bound"). Her dialogue writes a line
// for every event of hers into it for as long as she runs (EventsPath), and nothing ever took a line away: in a car
// that runs for years the file would fill her partition. Nothing of hers reads it back; it is there for whoever
// looks into what happened.
//
// The bound: when a line would take the file past its limit, the file is set aside as NAME.1 (the one set aside
// before it is gone) and the line begins a new one. So she keeps her newest events, between one and two limits of
// them, in whole lines: a line is never cut, and never in both files.

import (
	"os"
	"sync"
)

// EventsBound: her events' file is set aside when a line would take it past this many bytes; with the one set aside
// before, she keeps at most twice this.
const EventsBound = 8 << 20

type boundedFile struct {
	mu    sync.Mutex
	path  string
	limit int64
	f     *os.File // nil: it could not be opened anew; tried again at the next line
	size  int64
	shut  bool
}

// openBounded opens the file at path to be written at its end (made if it is not there), never past limit bytes.
func openBounded(path string, limit int64) (*boundedFile, error) {
	b := &boundedFile{path: path, limit: limit}
	if err := b.open(0); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *boundedFile) open(more int) error {
	f, err := os.OpenFile(b.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|more, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	b.f, b.size = f, st.Size()
	return nil
}

// Write: one line of hers, whole (her dialogue writes each event in one call).
func (b *boundedFile) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.shut {
		return 0, os.ErrClosed
	}
	if b.f == nil {
		if err := b.open(os.O_TRUNC); err != nil {
			return 0, err
		}
	}
	// a file with nothing in it takes any line: one line longer than the limit is kept whole, alone
	if b.size > 0 && b.size+int64(len(p)) > b.limit {
		b.f.Close()
		b.f = nil
		more := 0
		if os.Rename(b.path, b.path+".1") != nil {
			more = os.O_TRUNC // it cannot be set aside: begun anew where it is; the bound goes before the older lines
		}
		if err := b.open(more); err != nil {
			return 0, err
		}
	}
	n, err := b.f.Write(p)
	b.size += int64(n)
	return n, err
}

func (b *boundedFile) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.shut = true
	if b.f == nil {
		return nil
	}
	f := b.f
	b.f = nil
	return f.Close()
}
