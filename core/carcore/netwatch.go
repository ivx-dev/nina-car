package carcore

import (
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// Her services over the network tried again soon, and at once when the network changes (the owner, 28 December 2026,
// on a Pi that started with no internet: "it doesnt see and doesnt retry services"; revisor's shape: 1 s doubling to
// 60 s with jitter, at once on a change of the network if that is cheap to see, one log line per change of state).
//
// retryWait is the wait after failures in a row; netWatch tells of a change of this machine's network: a link, an
// address or a route that came or went, as the kernel says it on a netlink socket (no polling, nothing read but the
// kinds of message). Who waits after a failure takes a change as a reason to try now.

// retryFirst, retryMost: the waits after a failure, doubling between. (Variables for her tests alone.)
var retryFirst, retryMost = time.Second, 60 * time.Second

// retryJitter: the factor of each wait, so that the services of one car, and many cars after one outage, do not all
// try in the same second. (A variable for her tests alone: theirs is 1.)
var retryJitter = func() float64 { return 0.8 + 0.4*rand.Float64() }

// retryWait: the wait before the next try after failures in a row (1 or more): retryFirst, twice as long after each,
// never more than retryMost, times retryJitter.
func retryWait(failures int) time.Duration {
	d := retryFirst
	for i := 1; i < failures && d < retryMost; i++ {
		d *= 2
	}
	return time.Duration(float64(min(d, retryMost)) * retryJitter())
}

// netWatch tells each who asked (Changed) of a change of this machine's network, coalesced: one waiting tell however
// many changes came meanwhile. A nil netWatch tells nothing (its Changed is a channel that never says anything).
type netWatch struct {
	mu   sync.Mutex
	subs []chan struct{}
}

// Changed: a channel told once after any number of changes since it was last read.
func (w *netWatch) Changed() <-chan struct{} {
	if w == nil {
		return nil
	}
	c := make(chan struct{}, 1)
	w.mu.Lock()
	w.subs = append(w.subs, c)
	w.mu.Unlock()
	return c
}

// tell: each channel is told, without waiting for any.
func (w *netWatch) tell() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range w.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

// netGroups: what the kernel tells: links, IPv4 and IPv6 addresses and routes.
const netGroups = unix.RTMGRP_LINK | unix.RTMGRP_IPV4_IFADDR | unix.RTMGRP_IPV6_IFADDR | unix.RTMGRP_IPV4_ROUTE | unix.RTMGRP_IPV6_ROUTE

// watchNet: a netWatch of this machine's network until ctx ends. Where the kernel will not open the socket (a sandbox),
// it is said once and nothing is told: the services still try again on their own waits.
func watchNet(ctx context.Context, log func(kind string, data map[string]any)) *netWatch {
	w := &netWatch{}
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, unix.NETLINK_ROUTE)
	if err == nil {
		if err = unix.Bind(fd, &unix.SockaddrNetlink{Family: unix.AF_NETLINK, Groups: netGroups}); err != nil {
			unix.Close(fd)
		}
	}
	if err != nil {
		log("net_unwatched", map[string]any{"why": err.Error()})
		return w
	}
	f := os.NewFile(uintptr(fd), "netlink") // non-blocking: read through Go's poller, and ended by its Close
	go func() {
		<-ctx.Done()
		f.Close()
	}()
	go func() {
		buf := make([]byte, 64<<10)
		for {
			if _, err := f.Read(buf); err != nil {
				if ctx.Err() != nil {
					return
				}
				if !errors.Is(err, unix.ENOBUFS) { // a full buffer lost some messages: it changed all the same
					log("net_unwatched", map[string]any{"why": err.Error()})
					return
				}
			}
			w.tell()
		}
	}()
	return w
}
