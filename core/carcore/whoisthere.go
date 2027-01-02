package carcore

import (
	"github.com/nina-ai-dev/nina-core/dialoguegate"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	"github.com/nina-ai-dev/nina-car/core/carcore/contracts"
)

// Who is there, whose the matter is, and whether the one who speaks has a known seat: three readings of her world's
// contracts (car_company's company and makers, car_cabin's turn_seat) that no log may have. Her core tells them beneath everything that writes a question
// down (core.Config.TurnReadings).
//
// The cabin's sensor says that a seat is taken, and not by whom; an empty seat is one where it saw nothing. So two taken
// seats are company, and nothing here ever says that somebody is alone.
//
// Nothing in the car knows who made a picture or a recording: the makers' reading is the contract's unknown for each matter
// it is told of, with every question, so that her rules hear that it is not known and do not take silence for nobody's.

const (
	companyPort  = "car_company/company"
	makersPort   = "car_company/makers"
	turnSeatPort = "car_cabin/turn_seat"
)

// whoIsThere: LOOK is the cabin now; SEATED: the one taken seat is where a turn comes from (Options.LoneSeat).
func whoIsThere(set *contracts.Set, look func() cabin.Look, seated bool) func(from string, person bool) []string {
	company, _ := set.Port(companyPort)
	makers, _ := set.Port(makersPort)
	seat, hasSeat := set.Port(turnSeatPort)
	return func(from string, person bool) (out []string) {
		l := look()
		taken := 0
		for _, s := range l.Seats {
			if l.Answers && l.Present(s.Position) {
				taken++
			}
		}
		word := "" // the contract's unknown
		if taken > 1 {
			word = "with_others"
		}
		for _, k := range company.ToldFor {
			out = append(out, company.Atom(k, word))
		}
		for _, k := range makers.ToldFor {
			out = append(out, makers.Atom(k, "")) // the contract's unknown
		}
		if hasSeat && person {
			word := ""
			if from == dialoguegate.FromWheel || seated && loneSeat(l) != "" {
				word = "named"
			}
			out = append(out, seat.Atom("", word))
		}
		return out
	}
}
