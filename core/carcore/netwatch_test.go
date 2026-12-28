package carcore

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// THE WAIT AFTER FAILURES DOUBLES FROM A SECOND TO A MINUTE, EACH WITH ITS JITTER: 1, 2, 4 ... 32 s, then 60 s for
// good; each wait between 0.8 and 1.2 times its own. CONTROL: the waits are not all the same (the jitter is there).
func TestTheWaitAfterFailuresDoublesToAMinuteWithJitter(t *testing.T) {
	was := retryJitter
	retryJitter = func() float64 { return 1 }
	var got []string
	for n := 1; n <= 9; n++ {
		got = append(got, retryWait(n).String())
	}
	retryJitter = was
	if want := "1s 2s 4s 8s 16s 32s 1m0s 1m0s 1m0s"; strings.Join(got, " ") != want {
		t.Errorf("after 1 to 9 failures: %v, want %s", got, want)
	}
	seen := map[time.Duration]bool{}
	for i := 0; i < 50; i++ {
		d := retryWait(7)
		if d < 48*time.Second || d > 72*time.Second {
			t.Fatalf("a minute's wait with its jitter: %v", d)
		}
		seen[d] = true
	}
	if len(seen) < 2 {
		t.Error("CONTROL: fifty waits of a minute were all the same: no jitter")
	}
}

// A CHANGE OF THE NETWORK TRIES HER MIND AT ONCE: her waits are long (a minute), her mind is away; the network
// changes and she is tried within a moment, and reached once it is there. CONTROL: without a change nothing is tried
// within the wait; and a change while she is reached tries nothing.
func TestAChangeOfTheNetworkTriesHerMindAtOnce(t *testing.T) {
	fastMind(t, time.Minute, time.Minute)
	f := &awayMind{why: "I can't reach my mind just now."}
	w := &netWatch{}
	m := f.reach()
	m.changed = w.Changed()
	goTry(t, m)
	time.Sleep(100 * time.Millisecond)
	if n, _ := f.count(); n != 0 {
		t.Fatalf("CONTROL: %d tries before the first wait of a minute ended", n)
	}
	w.tell() // the network changed, still away
	waitFor(t, "a try after the network changed", func() bool { n, _ := f.count(); return n == 1 })
	f.mu.Lock()
	f.up = true
	f.mu.Unlock()
	w.tell() // it came
	waitFor(t, "her mind reached after the network came", func() bool { return f.reach().unreachable() == "" })
	n, logged := f.count()
	if strings.Join(logged, " ") != "mind_unreached mind_reached" {
		t.Fatalf("her log: %v, want one line of each change", logged)
	}
	w.tell() // CONTROL: reached, a change tries nothing
	time.Sleep(100 * time.Millisecond)
	if m, _ := f.count(); m != n {
		t.Fatalf("CONTROL: reached, a change of the network tried her mind %d more times", m-n)
	}
}

// waitFor: cond within two seconds, or the test fails with what.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); !cond(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("no %s within 2 s", what)
		}
	}
}

// netInside: set in the test's own process when it runs in a network of its own (TestTheKernelTellsOfANetworkChange).
const netInside = "CARCORE_NET_INSIDE"

// THE KERNEL TELLS OF A NETWORK CHANGE: in a network namespace of its own (unshare -rn: no privilege, and nothing of
// this machine's network touched) the watch is opened; its loopback is put up, and the watch tells within a moment.
// CONTROL: before the change it told nothing.
func TestTheKernelTellsOfANetworkChange(t *testing.T) {
	if os.Getenv(netInside) == "" {
		if _, err := exec.LookPath("unshare"); err != nil {
			t.Skip("no unshare here")
		}
		if err := exec.Command("unshare", "-rn", "true").Run(); err != nil {
			t.Skipf("no network namespace of its own here: %v", err)
		}
		inside := exec.Command("unshare", "-rn", os.Args[0], "-test.run=^TestTheKernelTellsOfANetworkChange$", "-test.v")
		inside.Env = append(os.Environ(), netInside+"=1")
		out, err := inside.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- PASS") {
			t.Fatalf("in a network of its own: %v\n%s", err, out)
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var said []string
	w := watchNet(ctx, func(kind string, _ map[string]any) { said = append(said, kind) })
	if len(said) != 0 {
		t.Fatalf("the watch did not open: %v", said)
	}
	changed := w.Changed()
	select {
	case <-changed:
		t.Fatal("CONTROL: told of a change before any")
	case <-time.After(100 * time.Millisecond):
	}
	if out, err := exec.Command("ip", "link", "set", "lo", "up").CombinedOutput(); err != nil {
		t.Skipf("ip: %v %s", err, out)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("the loopback came up, and the watch did not tell")
	}
}

// THE CAR TRIES HER MIND WHEN ITS NETWORK CHANGES: her mind away at her start and her waits a minute long; its key
// file is placed (the network is there) and her car's network watch tells of a change: she is reached within a
// moment, with no restart. CONTROL: placed without a change, she is not reached before the minute.
func TestTheCarTriesHerMindWhenItsNetworkChanges(t *testing.T) {
	fastMind(t, time.Minute, time.Minute)
	home, mindKey := homeWithMindAway(t)
	runningCar(t, home, nil, func(c *Car) {
		if err := os.WriteFile(mindKey, []byte("KEY=test-only\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(300 * time.Millisecond)
		if why := c.D.Status().Unreachable; why == "" {
			t.Fatal("CONTROL: reached before the minute's wait, with no change of the network")
		}
		c.net.tell()
		waitFor(t, "her mind reached after her network changed", func() bool { return c.D.Status().Unreachable == "" })
	})
}
