package carcore

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	vo "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/vehicle_observer"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// Her car core loads the judging packages it is given, each named in her log as taken or refused with why, and the
// world their readings are answered from is her own two sources: the car's state as State Management says it and
// the seats as the Vehicle Observer says them, each with its source's name and the age of its last answer. With the
// car's real rules, a stand-in State Management and a stand-in observer.
func TestHerCarCoreLoadsAJudgeAndAnswersFromHerOwnSources(t *testing.T) {
	sm := standIn(t, "PARKED")
	sat := func(rear vo.SeatOccupancy, stay uint64) *vo.CabinSeats {
		return &vo.CabinSeats{Source: vo.CarAreaSource_CarAreaSource_CAR_AREA_STAND_IN, Seat: []*vo.CabinSeat{
			{Position: "driver_seat", Occupancy: vo.SeatOccupancy_SeatOccupancy_SEAT_TAKEN, Stay: 5},
			{Position: "rear_seat", Occupancy: rear, Stay: stay}}}
	}
	obs := &seated{say: sat(vo.SeatOccupancy_SeatOccupancy_SEAT_TAKEN, 8)}
	was := askSeats
	askSeats = func() func(context.Context) (*vo.CabinSeats, error) { return obs.ask }
	t.Cleanup(func() { askSeats = was })
	home, empty := startHome(t), t.TempDir()
	steward := filepath.Join("port", "testjudge", "steward", "rules", "build")
	warden := filepath.Join("port", "testjudge", "warden", "rules", "build")
	runningWith(t, Options{Home: home, Rules: []string{shipped(t, true)}, BenchJudges: []string{steward, warden, empty}, BenchHold: []string{"music"}}, func(c *Car) {
		if got := c.K.Cfg.HoldClasses; len(got) != 1 || got[0] != "music" { // the test build's hold reaches her core as given
			t.Errorf("the classes held for a yes: %v", got)
		}
		s := c.world.Snapshot(map[string]any{"thing": "rear_air"})
		if !s.Holds("car(parked)") || !s.Holds("present(rear_seat)") || !s.Holds("present(driver_seat)") || !s.Holds("about(rear_air)") ||
			s.Car.Source != carstate.SourceSM || s.Cabin.Source != "stand_in" || !s.Cabin.Answers ||
			s.Car.Age < 0 || s.Car.Age > carstate.Valid || s.Cabin.Age < 0 || s.Cabin.Age > cabin.Valid {
			t.Errorf("parked, somebody in the rear: %+v", s)
		}
		obs.set(sat(vo.SeatOccupancy_SeatOccupancy_SEAT_EMPTY, 0))
		sm.say("DRIVING")
		time.Sleep(cabin.Every + 300*time.Millisecond)
		if s = c.world.Snapshot(nil); !s.Holds("car(driving)") || s.Holds("car(parked)") || s.Holds("present(rear_seat)") || !s.Holds("present(driver_seat)") || s.Thing != "" {
			t.Errorf("driving, the rear empty: %+v", s)
		}
		// both sources silent: unknown, nobody present, and the ages say so
		sm.say("")
		obs.set(nil)
		time.Sleep(cabin.Valid + cabin.Every + 300*time.Millisecond)
		if s = c.world.Snapshot(nil); !s.Holds("car(state_unknown)") || s.Holds("present(driver_seat)") || s.Cabin.Answers || s.Cabin.Age <= cabin.Valid {
			t.Errorf("both sources silent: %+v", s)
		}
	})
	L, err := nlog.Open(LogPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	var judges []map[string]any
	loaded := 0
	L.Read(context.Background(), 0, func(e nlog.Event) error {
		switch e.Kind {
		case "judge":
			row := map[string]any{}
			json.Unmarshal(e.Data, &row)
			judges = append(judges, row)
		case "package-loaded":
			if strings.Contains(string(e.Data), `"plugin":"steward"`) {
				loaded++
			}
		}
		for _, word := range []string{"driver_seat", "rear_seat", "present(", "episode", "occupancy"} {
			if strings.Contains(string(e.Data), word) {
				t.Errorf("her log's row %s %s has %q: %s", e.Stream, e.Kind, word, e.Data)
			}
		}
		return nil
	})
	if len(judges) != 3 || loaded != 1 {
		t.Fatalf("her log's rows of the judges: %v (the steward loaded %d times)", judges, loaded)
	}
	why := func(i int) string { s, _ := judges[i]["why"].(string); return s }
	if judges[0]["judge"] != "steward" || judges[0]["taken"] != true || judges[0]["bench"] != true || judges[0]["folder"] != steward || why(0) != "" {
		t.Errorf("the steward: %v", judges[0])
	}
	// a second judge of a class that has one: her core's own refusal (what her host cannot tell: the port's test)
	if judges[1]["judge"] != "warden" || judges[1]["taken"] != false || !strings.Contains(why(1), "heating is judged by steward already") {
		t.Errorf("the warden, a second judge of the steward's class: %v", judges[1])
	}
	if judges[2]["judge"] != "" || judges[2]["taken"] != false || !strings.Contains(why(2), "no built package") {
		t.Errorf("an empty folder: %v", judges[2])
	}
}
