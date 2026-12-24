package carcore

// Her events' file never passes its bound (bounded.go; ivx-controller's orders for her core: "the log's bound").

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// numbers: the "n" of every line of a file of JSON lines, each line whole (a line that does not parse fails the test).
func numbers(t *testing.T, path string) []int {
	t.Helper()
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []int
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var l struct{ N *int }
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil || l.N == nil {
			t.Fatalf("%s: a line that is not whole: %q (%v)", filepath.Base(path), sc.Text(), err)
		}
		out = append(out, *l.N)
	}
	return out
}

func sizeOf(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

// THE FILE NEVER PASSES ITS BOUND, AND WHAT SHE KEEPS IS HER NEWEST, IN WHOLE LINES: after every line of two thousand,
// the file and the one set aside are each within the limit; at the end the two hold consecutive lines up to the last
// one written, none twice, none cut, and more than one limit's worth of them is not lost (the one set aside is
// there). CONTROL: with a limit nothing reaches, every line is in the one file and nothing is set aside.
func TestHerEventsFileNeverPassesItsBound(t *testing.T) {
	const limit = 4000
	path := filepath.Join(t.TempDir(), "events.jsonl")
	b, err := openBounded(path, limit)
	if err != nil {
		t.Fatal(err)
	}
	const lines = 2000
	for n := 0; n < lines; n++ {
		line := fmt.Sprintf(`{"ev":"said","n":%d,"text":%q}`+"\n", n, strings.Repeat("x", n%90))
		if w, err := b.Write([]byte(line)); err != nil || w != len(line) {
			t.Fatalf("line %d: %d %v", n, w, err)
		}
		if a, o := sizeOf(path), sizeOf(path+".1"); a > limit || o > limit || a == 0 {
			t.Fatalf("after line %d: the file has %d bytes, the one set aside %d; the limit is %d", n, a, o, limit)
		}
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write([]byte("{}\n")); err == nil {
		t.Error("a line was taken after the file was closed")
	}
	kept := append(numbers(t, path+".1"), numbers(t, path)...)
	if len(kept) == 0 || kept[len(kept)-1] != lines-1 {
		t.Fatalf("the last line kept is not the last one written: %v", kept[max(0, len(kept)-3):])
	}
	for i := 1; i < len(kept); i++ {
		if kept[i] != kept[i-1]+1 {
			t.Fatalf("the lines kept are not consecutive: %d after %d", kept[i], kept[i-1])
		}
	}
	if set := numbers(t, path+".1"); len(set) < 20 || sizeOf(path+".1") < limit-200 {
		t.Errorf("the one set aside holds %d lines in %d bytes: it should be nearly a limit's worth (%d)", len(set), sizeOf(path+".1"), limit)
	}
	if others, _ := filepath.Glob(path + ".*"); len(others) != 1 {
		t.Errorf("files beside her events' file: %v, want the one set aside only", others)
	}

	// CONTROL
	whole := filepath.Join(t.TempDir(), "events.jsonl")
	c, err := openBounded(whole, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < lines; n++ {
		fmt.Fprintf(c, `{"ev":"said","n":%d}`+"\n", n)
	}
	c.Close()
	if got := numbers(t, whole); len(got) != lines || sizeOf(whole+".1") != 0 {
		t.Errorf("CONTROL: with a limit nothing reaches: %d lines, %d bytes set aside", len(got), sizeOf(whole+".1"))
	}
}

// WHAT SHE FINDS AT HER START: a file an older core left past the bound is set aside by her first line, and her
// lines go on in a new one; a file within the bound is written on at its end, nothing lost.
func TestAFileLeftPastItsBoundIsSetAsideByHerFirstLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	var old strings.Builder
	for n := 0; n < 100; n++ {
		fmt.Fprintf(&old, `{"ev":"old","n":%d}`+"\n", n)
	}
	if err := os.WriteFile(path, []byte(old.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := openBounded(path, 1000) // the old file has about 2 KB
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(b, `{"ev":"new","n":100}`+"\n")
	b.Close()
	if set, now := numbers(t, path+".1"), numbers(t, path); len(set) != 100 || len(now) != 1 || now[0] != 100 {
		t.Errorf("after her first line: %d lines set aside, %v in the file; want the old hundred aside and her one line", len(set), now)
	}

	within := filepath.Join(t.TempDir(), "events.jsonl")
	os.WriteFile(within, []byte(`{"ev":"old","n":0}`+"\n"), 0o600)
	c, err := openBounded(within, 1000)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(c, `{"ev":"new","n":1}`+"\n")
	c.Close()
	if now := numbers(t, within); len(now) != 2 || sizeOf(within+".1") != 0 {
		t.Errorf("a file within the bound: %v, %d bytes set aside; want both lines in it", now, sizeOf(within+".1"))
	}
}

// ONE LINE LONGER THAN THE LIMIT is kept whole, alone in its file (never cut, never refused, and she does not set
// aside an empty file for it over and over); the next line sets it aside.
func TestALineLongerThanTheLimitIsKeptWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	b, err := openBounded(path, 200)
	if err != nil {
		t.Fatal(err)
	}
	long := fmt.Sprintf(`{"ev":"said","n":0,"text":%q}`+"\n", strings.Repeat("y", 900))
	fmt.Fprintf(b, `{"ev":"said","n":-1}`+"\n")
	if w, err := b.Write([]byte(long)); err != nil || w != len(long) {
		t.Fatalf("the long line: %d %v", w, err)
	}
	if now, set := numbers(t, path), numbers(t, path+".1"); len(now) != 1 || now[0] != 0 || len(set) != 1 || set[0] != -1 {
		t.Fatalf("after the long line: %v in the file, %v set aside", now, set)
	}
	fmt.Fprintf(b, `{"ev":"said","n":1}`+"\n")
	b.Close()
	if now, set := numbers(t, path), numbers(t, path+".1"); len(now) != 1 || now[0] != 1 || len(set) != 1 || set[0] != 0 {
		t.Errorf("after the line that followed: %v in the file, %v set aside", now, set)
	}
	// her first line at a start is a long one, and a file was set aside before: the new file is empty, so it takes
	// the line, and what was set aside stays (an empty file set aside in its place would lose it for nothing)
	fresh := filepath.Join(t.TempDir(), "events.jsonl")
	os.WriteFile(fresh+".1", []byte(`{"ev":"said","n":-5}`+"\n"), 0o600)
	c, err := openBounded(fresh, 200)
	if err != nil {
		t.Fatal(err)
	}
	c.Write([]byte(long))
	c.Close()
	if now, set := numbers(t, fresh), numbers(t, fresh+".1"); len(now) != 1 || now[0] != 0 || len(set) != 1 || set[0] != -5 {
		t.Errorf("a long first line into a new file: %v in the file, %v set aside; want the line, and what was set aside kept", now, set)
	}
}

// WHERE THE FILE CANNOT BE SET ASIDE (here: a folder with something in it stands where NAME.1 would be), the bound
// goes before the older lines: she begins anew in the same file, and it stays within the limit.
func TestWhereItCannotBeSetAsideTheBoundStillHolds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	if err := os.MkdirAll(filepath.Join(path+".1", "in the way"), 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := openBounded(path, 500)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 200; n++ {
		if _, err := fmt.Fprintf(b, `{"ev":"said","n":%d}`+"\n", n); err != nil {
			t.Fatalf("line %d: %v", n, err)
		}
		if a := sizeOf(path); a > 500 || a == 0 {
			t.Fatalf("after line %d the file has %d bytes; the limit is 500", n, a)
		}
	}
	b.Close()
	if now := numbers(t, path); len(now) == 0 || now[len(now)-1] != 199 {
		t.Errorf("her newest line is not the file's last: %v", now)
	}
}
