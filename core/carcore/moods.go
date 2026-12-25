package carcore

// Her moods in the car (ivx-controller's orders for her core, "her moods run in the car: her look, temperament,
// greeting"; claudia's steps/settings-vs-live.md, 24 December 2026: Nina Live's settings have Her look, Temperament,
// The hour, Activity, A mood holds, Mood swing; the car's have none of them).
//
// The whole of it is her common core's (nina-core persona and core): a deterministic temperament of slow cycles, the
// hour and what goes on pick one of her moods; a mood gives her voice a short block on how she speaks ("You are warm,
// relaxed and gentle…"), never what she knows or whether she helps; it holds a while. A car switched it off with one
// word (Temperament "-"), because a mood's face is drawn by her screens and the car's view had its own.
//
// OFF as a car ships: on only where her temperament's file is given (Options.Temperament, the program's
// -temperament), in the form of Nina Live's catalog/persona.yaml. A file that is not there or does not hold leaves
// her moods off and her log says why (row moods): she starts all the same. No image names a file today.
//
// With it on, as in Nina Live:
//   - her mood is evaluated at her beat (her file's "every", 15 minutes) and when what goes on changes; a new mood
//     is a row "persona" of her log and the block for her voice;
//   - her panel's event "persona" {artwork, mood, since, moon, override: the mood pinned or ""} tells her screens which of her looks goes
//     with it (the artwork's name: Nina Live's screens have a face for each; what the car's view draws is its own);
//   - her settings carry what her card's rows read (personas: the looks to choose from; weights, min_stay,
//     advantage), and two actions are taken, from her screens and from her settings' page: look (one of the looks
//     pinned, or auto) and temperament ({weights, min_stay, advantage}); kept across her starts with her other
//     settings.
//
// Her greeting runs with them (arrival.go: somebody sits where the cabin was empty), by her own switch, off until
// the person turns it on.
//
// Not in a car yet, and said so where it is asked: what goes on is only "music" or "talking" where her core has its music's
// word (a car's radio is the car's: not read here, so the hour and her cycles decide); whoever stands in for her
// speaks with Nina's mood meanwhile (in Nina Live each has a temperament file of its own).

import (
	temper "github.com/nina-ai-dev/nina-core/persona"
)

// moodActions: her panel's actions taken only where her moods run: her look (an artwork pinned, or auto) and her
// temperament's weights, how long a mood holds and how clearly a new one must win (nina-core core/settings.go).
// Her greeting's switch is with them (arrival.go): off until the person turns it on, as in Nina Live.
var moodActions = map[string]bool{"look": true, "temperament": true, "greet": true, "persona_hold": true}

// moodsOf: whether her moods run, and what her core is told (the file, or "-" for none). A file given that cannot be
// read or does not hold is told to her log and leaves them off.
func moodsOf(file string, log func(map[string]any)) (bool, string) {
	if file == "" {
		return false, "-"
	}
	c, err := temper.Load(file)
	if err != nil {
		log(map[string]any{"on": false, "file": file, "why": err.Error()})
		return false, "-"
	}
	log(map[string]any{"on": true, "file": file, "moods": len(c.Moods)})
	return true, file
}
