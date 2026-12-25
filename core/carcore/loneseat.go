package carcore

// Where a turn is heard from, without a sense for it (ivx-controller's orders for her core, "HeardFrom's seat"; its
// ruling of 25 December 2026: "'exactly one seat taken: whoever speaks sits there': it follows the owner's roles by
// seat (rear: guest) and needs no sense: BUILD IT BEHIND AN OPTION THAT IS OFF, on main, with its controls (two seats
// taken: as today; none known: as today); switching it on in a car is the owner's word, since a lone person in the
// rear would lose what the owner may do ... Nothing of new permission machinery with it: only who the turn is heard
// from.").
//
// Nothing in the car senses which seat a voice comes from, so every spoken word is the owner's (UnsensedSeats; the
// owner: "until the seat work is wired, as workaround treat all spoken words as driver/owner"). The seats give one
// thing without a sense: when exactly ONE seat is taken, whoever speaks sits there. With Options.LoneSeat her core is
// told that seat with each look at the cabin (Core.HeardFrom), and its table has the owner's roles by seat ("(owner,
// member, guest) == driver, right seat, rear/undetermined").
//
// WHAT COUNTS as one seat taken: the observer answers, EVERY seat of the car's map is known (taken by a stay that
// stands, or empty), and one is taken. Anything else (two taken, nobody, a seat not known, no answer) is as today:
// a turn from no seat, the owner's. So a car with a seat no sensor reads never takes a role from anybody.
//
// NOTHING OF A SEAT IS FOR A LOG: nothing here writes a row but the option's own (heard_from {lone_seat}). What her
// core and her rules do with a role is theirs, and unchanged.

import (
	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	"github.com/nina-ai-dev/nina-core/core"
)

// The car's map's positions (cabin.Seat.Position).
const (
	driverSeat = "driver_seat"
	frontSeat  = "front_seat"
	rearSeat   = "rear_seat"
)

// SeatedSeats is the car's table of seats where the cabin says where a turn came from: the owner's roles by seat. A
// turn from no seat ("": the cabin cannot say) is the owner's, as in UnsensedSeats; a position the table does not
// have is a guest's (the owner's "undetermined"). Her screens are at no seat: a touch is the owner's (the owner:
// "every touch is authorized").
func SeatedSeats() *core.Seats {
	return &core.Seats{Roles: map[string]string{"": core.Owner, driverSeat: core.Owner, frontSeat: core.Member, rearSeat: core.Guest}}
}

// loneSeat: the position of the one taken seat, where a look at the cabin is certain of it ("" where it is not).
func loneSeat(l cabin.Look) string {
	if !l.Answers {
		return ""
	}
	at := ""
	for _, s := range l.Seats {
		switch {
		case s.Occupancy == cabin.Taken && s.Episode != 0:
			if at != "" {
				return "" // two taken: who speaks is not known
			}
			at = s.Position
		case s.Occupancy != cabin.Empty:
			return "" // a seat not known (or taken by no stay that stands): somebody may sit there
		}
	}
	return at
}
