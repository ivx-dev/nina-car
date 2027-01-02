package carcore

import (
	"context"
	"testing"
)

// Her voice asks her port at each session and turn which tools it may have: a plugin that is switched off has none
// (port/switched_test.go says when that is), and a person who is switched off is nobody. Without plugins nothing is asked.
func TestOfferIsThePlugins(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	car, err := Open(ctx, Options{Home: carHome(t, "http://127.0.0.1:1", ""), Grpc: "unix:" + socket(t), Plugins: []string{installed(t, "The radio.")}})
	if err != nil {
		t.Fatal(err)
	}
	defer car.Log.Close()
	offer := voiceTools(nil, car.K, nil, car.port).Offer
	if offer == nil || !offer("home_timers") {
		t.Fatal("her tools are not asked for at each session")
	}
	if off := car.who.roots.off; off == nil || off("persona-elio") {
		t.Error("who can be here is not asked of IVI Core's list, or one is off that nobody switched off")
	}
	if voiceTools(nil, car.K, nil, nil).Offer != nil {
		t.Error("CONTROL: no plugins, and something is asked")
	}
}
