package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// With -car its rules are loaded into her director as at attach: what her link refuses there is said by the check. A
// verb whose port names no command its rules run passes the check of the files (its digest written anew) and is
// refused when loaded, by the verb. CONTROL: the test plugin as it is loads.
func TestWithTheCarItsRulesAreLoaded(t *testing.T) {
	car := os.Getenv("CAR_PERSONALITY")
	if car == "" {
		t.Skip("CAR_PERSONALITY not set")
	}
	dir := filepath.Join(t.TempDir(), "web-radio")
	if out, err := exec.Command("cp", "-r", "../../carcore/port/testdata/web-radio", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := check(dir, false, "radio", car); err != nil {
		t.Fatalf("CONTROL: the test plugin is not loaded: %v", err)
	}
	// a class that readings.yaml says goes on, and that its rules neither begin nor end: said with the car only
	readings := filepath.Join(dir, "nina/readings.yaml")
	was, err := os.ReadFile(readings)
	if err != nil || !strings.Contains(string(was), "\n  music: {") {
		t.Fatalf("the test plugin's readings name no class that goes on (%v)", err)
	}
	if err := os.WriteFile(readings, []byte(strings.Replace(string(was), "\n  music: {", "\n  cooking: {", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := check(dir, false, "radio", ""); err != nil {
		t.Fatalf("the files alone cannot know her classes: %v", err)
	}
	if err := check(dir, false, "radio", car); err == nil || !strings.Contains(err.Error(), `going: web_radio: none of its offers begins or ends "cooking"`) {
		t.Fatalf("a class its rules do not keep: %v", err)
	}
	if err := os.WriteFile(readings, was, 0o644); err != nil {
		t.Fatal(err)
	}
	rows := filepath.Join(dir, "nina/rules/build/port.rows")
	b, err := os.ReadFile(rows)
	if err != nil || !strings.Contains(string(b), "\nh radio_play play\n") {
		t.Fatalf("the test plugin's port has no command for radio_play (%v)", err)
	}
	if err := os.WriteFile(rows, []byte(strings.Replace(string(b), "\nh radio_play play\n", "\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := check(dir, false, "radio", ""); err == nil || !strings.Contains(err.Error(), "does not have the digest") {
		t.Fatalf("rules changed after their digest: %v", err)
	}
	if err := check(dir, true, "radio", ""); err != nil { // the files alone: nothing to say
		t.Fatalf("without the car: %v", err)
	}
	err = check(dir, false, "radio", car)
	if err == nil || !strings.Contains(err.Error(), "her director does not take its rules") ||
		!strings.Contains(err.Error(), "RADIO_PLAY: its port says no command its rules run") {
		t.Fatalf("a verb with no command, loaded: %v", err)
	}
	if err := check(dir, false, "radio", filepath.Join(t.TempDir(), "none")); err == nil || !strings.Contains(err.Error(), "0 images") {
		t.Errorf("a car that is not there: %v", err)
	}
}
