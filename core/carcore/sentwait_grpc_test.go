//go:build grpc

package carcore

import (
	"context"
	"testing"
	"time"
)

// HER CORE TAKES THE WAIT OF THE CAR'S OPTIONS (Options.SentWait, -sent-wait): given, her core has it; not given (a car
// as it ships), it has the car's 600 ms (ivx-controller, 25 December 2026: "600 ms as the default of nina-car-core
// itself (the flag stays to change or switch it off), so that no unit has to remember it"); negative, it has none. What the wait does is tested with her real core and port in carcore/port
// (TestADeedThePluginConfirmsWithinHerWaitIsAnsweredAsDone).
func TestHerCoreTakesTheWaitOfTheCarsOptions(t *testing.T) {
	for given, want := range map[time.Duration]time.Duration{300 * time.Millisecond: 300 * time.Millisecond, 0: 600 * time.Millisecond, -1: 0} {
		ctx, cancel := context.WithCancel(context.Background())
		car, err := Open(ctx, Options{Home: startHome(t), Grpc: "unix:" + socket(t), SentWait: given})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- car.Run(ctx) }()
		if got := car.K.Cfg.SentWait; got != want {
			t.Errorf("the option %v: her core's wait %v, want %v", given, got, want)
		}
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("her core did not end in 10 s")
		}
	}
}
