//go:build grpc

package carcore

import (
	"context"
	"testing"
	"time"
)

// HER CORE TAKES THE WAIT OF THE CAR'S OPTIONS (Options.SentWait, -sent-wait): given, her core has it; not given (a car
// as it ships), it has none. What the wait does is tested with her real core and port in carcore/port
// (TestADeedThePluginConfirmsWithinHerWaitIsAnsweredAsDone).
func TestHerCoreTakesTheWaitOfTheCarsOptions(t *testing.T) {
	for _, want := range []time.Duration{600 * time.Millisecond, 0} {
		ctx, cancel := context.WithCancel(context.Background())
		car, err := Open(ctx, Options{Home: startHome(t), Grpc: "unix:" + socket(t), SentWait: want})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- car.Run(ctx) }()
		if got := car.K.Cfg.SentWait; got != want {
			t.Errorf("her core's wait: %v, want %v", got, want)
		}
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("her core did not end in 10 s")
		}
	}
}
