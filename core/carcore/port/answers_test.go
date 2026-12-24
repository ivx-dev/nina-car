package port

// answers.yaml: the numbers of a plugin's answers that are said whole (pack.go, at answersFile).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

// weatherLike: a model with a day (low, high, rain; floats), a step (celsius and wind, floats; a list of rain; hours,
// words) and a forecast of both, in the package w.
func weatherLike(t *testing.T) (*protoregistry.Files, protoreflect.FileDescriptor) {
	t.Helper()
	str, f32, f64, u32, msg := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), descriptorpb.FieldDescriptorProto_TYPE_FLOAT.Enum(),
		descriptorpb.FieldDescriptorProto_TYPE_DOUBLE.Enum(), descriptorpb.FieldDescriptorProto_TYPE_UINT32.Enum(), descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
	yes := descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum()
	one, many := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	field := func(name string, n int32, k *descriptorpb.FieldDescriptorProto_Type, l *descriptorpb.FieldDescriptorProto_Label, of string) *descriptorpb.FieldDescriptorProto {
		f := &descriptorpb.FieldDescriptorProto{Name: proto.String(name), Number: proto.Int32(n), Type: k, Label: l}
		if of != "" {
			f.TypeName = proto.String(of)
		}
		return f
	}
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{Name: proto.String("w.proto"), Package: proto.String("w"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Day"), Field: []*descriptorpb.FieldDescriptorProto{
				field("low", 1, f32, one, ""), field("high", 2, f64, one, ""), field("rain", 3, f32, one, "")}},
			{Name: proto.String("Now"), Field: []*descriptorpb.FieldDescriptorProto{
				field("invented", 1, yes, one, ""), field("stand_in", 2, yes, one, ""), field("words", 3, str, one, ""),
				field("flags", 4, yes, many, ""), field("today", 5, msg, many, ".w.Day")}},
			{Name: proto.String("Step"), Field: []*descriptorpb.FieldDescriptorProto{
				field("celsius", 1, f32, one, ""), field("wind", 2, f32, one, ""), field("hours", 3, u32, one, ""),
				field("words", 4, str, one, ""), field("rain", 5, f32, many, "")}},
			{Name: proto.String("Ahead"), Field: []*descriptorpb.FieldDescriptorProto{
				field("steps", 1, msg, many, ".w.Step"), field("days", 2, msg, many, ".w.Day")}}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	files := &protoregistry.Files{}
	if err := files.RegisterFile(file); err != nil {
		t.Fatal(err)
	}
	return files, file
}

func answers(t *testing.T, text string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "answers.yaml")
	if text != "-" {
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// THE NUMBERS A PLUGIN NAMES ARE SAID WHOLE, A HALF UP, AS A CARD ROUNDS THEM (ivx-image, 25 December 2026: "a high
// of five" beside a card that showed 6; ivx-controller's ruling (A)): 5.5 and 5.6 are 6, 5.4 is 5, -0.5 is 0, -1.5 is
// -1, -3.6 is -4; a float and a double; each element of a list; inside a message of a list. What it does not name
// keeps its tenths (the day's rain, a step's wind), and a whole number or a text is as it was. CONTROL: a pack that
// names nothing says the tenths.
func TestTheNumbersAPluginNamesAreSaidWholeAHalfUp(t *testing.T) {
	files, file := weatherLike(t)
	p := &Pack{}
	if why := p.readAnswers(answers(t, "# said whole\nwhole:\n  Day: [low, high]\n  w.Step: [celsius, rain]\n"), files, "w"); len(why) != 0 {
		t.Fatal(why)
	}
	day, step, ahead := file.Messages().ByName("Day"), file.Messages().ByName("Step"), file.Messages().ByName("Ahead")
	aDay := func(low float32, high float64, rain float32) protoreflect.Message {
		d := dynamicpb.NewMessage(day)
		d.Set(day.Fields().ByName("low"), protoreflect.ValueOfFloat32(low))
		d.Set(day.Fields().ByName("high"), protoreflect.ValueOfFloat64(high))
		d.Set(day.Fields().ByName("rain"), protoreflect.ValueOfFloat32(rain))
		return d
	}
	for _, c := range []struct {
		low  float32
		high float64
		want string
	}{
		{2.5, 5.6, `{"high":6,"low":3,"rain":1.2}`},
		{2.4, 5.5, `{"high":6,"low":2,"rain":1.2}`},
		{-0.5, 5.4, `{"high":5,"low":0,"rain":1.2}`},
		{-1.5, 5.49, `{"high":5,"low":-1,"rain":1.2}`},
		{-3.6, -0.4, `{"high":0,"low":-4,"rain":1.2}`},
		{0, 0, `{"high":0,"low":0,"rain":1.2}`},
	} {
		if got := p.Words(aDay(c.low, c.high, 1.2)); got != c.want {
			t.Errorf("a day of %v to %v: %s, want %s", c.low, c.high, got, c.want)
		}
	}
	s := dynamicpb.NewMessage(step)
	s.Set(step.Fields().ByName("celsius"), protoreflect.ValueOfFloat32(20.5))
	s.Set(step.Fields().ByName("wind"), protoreflect.ValueOfFloat32(3.7))
	s.Set(step.Fields().ByName("hours"), protoreflect.ValueOfUint32(3))
	s.Set(step.Fields().ByName("words"), protoreflect.ValueOfString("light rain"))
	for _, r := range []float32{0.4, 0.5, 2.49} {
		s.Mutable(step.Fields().ByName("rain")).List().Append(protoreflect.ValueOfFloat32(r))
	}
	if got, want := p.Words(s), `{"celsius":21,"hours":3,"rain":[0,1,2],"wind":3.7,"words":"light rain"}`; got != want {
		t.Errorf("a step: %s, want %s", got, want)
	}
	a := dynamicpb.NewMessage(ahead)
	a.Mutable(ahead.Fields().ByName("steps")).List().Append(protoreflect.ValueOfMessage(s))
	a.Mutable(ahead.Fields().ByName("days")).List().Append(protoreflect.ValueOfMessage(aDay(2.5, 5.6, 0.2)))
	if got, want := p.Words(a), `{"days":[{"high":6,"low":3,"rain":0.2}],"steps":[{"celsius":21,"hours":3,"rain":[0,1,2],"wind":3.7,"words":"light rain"}]}`; got != want {
		t.Errorf("inside a forecast: %s, want %s", got, want)
	}
	// CONTROL: a pack with no answers.yaml, and one whose file is empty: the tenths, as before
	for _, text := range []string{"-", "", "# nothing\n"} {
		none := &Pack{}
		if why := none.readAnswers(answers(t, text), files, "w"); len(why) != 0 || none.said.whole != nil || none.said.always != nil {
			t.Fatalf("answers.yaml %q: %v %v", text, why, none.said)
		}
		if got, want := none.Words(aDay(2.5, 5.6, 1.2)), `{"high":5.6,"low":2.5,"rain":1.2}`; got != want {
			t.Errorf("CONTROL, answers.yaml %q: %s, want %s", text, got, want)
		}
	}
}

// A YES-OR-NO A PLUGIN NAMES IS SAID WHEN IT IS NO, TOO (claudia's count, 25 December 2026: a real forecast called
// invented in 2 of 10, because the prompt's rule turned on a key that is missing when it is false): "invented": false
// is there, and true when it is true. A yes-or-no it does not name is left out when it is no, as before. CONTROL: a
// pack that names none leaves both out.
func TestAYesOrNoAPluginNamesIsSaidWhenItIsNo(t *testing.T) {
	files, file := weatherLike(t)
	p := &Pack{}
	if why := p.readAnswers(answers(t, "always:\n  Now: [invented]\nwhole:\n  Day: [high]\n"), files, "w"); len(why) != 0 {
		t.Fatal(why)
	}
	now, day := file.Messages().ByName("Now"), file.Messages().ByName("Day")
	n := dynamicpb.NewMessage(now)
	if got, want := p.Words(n), `{"invented":false}`; got != want {
		t.Errorf("real weather: %s, want %s", got, want)
	}
	d := dynamicpb.NewMessage(day)
	d.Set(day.Fields().ByName("high"), protoreflect.ValueOfFloat64(5.5))
	n.Mutable(now.Fields().ByName("today")).List().Append(protoreflect.ValueOfMessage(d))
	n.Set(now.Fields().ByName("stand_in"), protoreflect.ValueOfBool(true))
	if got, want := p.Words(n), `{"invented":false,"stand_in":true,"today":[{"high":6,"low":0,"rain":0}]}`; got != want {
		t.Errorf("real weather of a stand-in place: %s, want %s", got, want)
	}
	n.Set(now.Fields().ByName("invented"), protoreflect.ValueOfBool(true))
	n.Clear(now.Fields().ByName("stand_in"))
	if got, want := p.Words(n), `{"invented":true,"today":[{"high":6,"low":0,"rain":0}]}`; got != want {
		t.Errorf("invented weather: %s, want %s", got, want)
	}
	if got, want := (&Pack{}).Words(dynamicpb.NewMessage(now)), `{}`; got != want {
		t.Errorf("CONTROL, a pack that names none: %s, want %s", got, want)
	}
}

// answers.yaml IS READ STRICTLY: a message the model has not, a field it has not, a field that is no float (a whole
// number, a text, a message), a key the file's form has not: each said in words, and all of a file's faults at once.
func TestAnswersAreReadStrictly(t *testing.T) {
	files, _ := weatherLike(t)
	for text, want := range map[string][]string{
		"whole:\n  Night: [low]\n":                           {"answers.yaml: whole: the model has no message Night"},
		"whole:\n  Day: [low, hi]\n":                         {`answers.yaml: whole: Day has no float field "hi"`},
		"whole:\n  Step: [hours, words]\n  Ahead: [steps]\n": {`Step has no float field "hours"`, `Step has no float field "words"`, `Ahead has no float field "steps"`},
		"halves:\n  Day: [low]\n":                            {"answers.yaml", "halves"},
		"always:\n  Now: [words, flags, today]\n":            {`answers.yaml: always: Now has no yes-or-no field "words"`, `Now has no yes-or-no field "flags"`, `Now has no yes-or-no field "today"`},
		"always:\n  Dusk: [invented]\n":                      {"answers.yaml: always: the model has no message Dusk"},
		"whole: [Day]\n":                                     {"answers.yaml"},
	} {
		p := &Pack{}
		why := p.readAnswers(answers(t, text), files, "w")
		var said []string
		for _, e := range why {
			said = append(said, e.Error())
		}
		all := strings.Join(said, "\n")
		for _, w := range want {
			if !strings.Contains(all, w) {
				t.Errorf("%q: said %q, want %q in it", text, all, w)
			}
		}
		if len(why) < len(want)-1 || len(why) == 0 {
			t.Errorf("%q: %d faults said: %q", text, len(why), all)
		}
	}
}

// A PLUGIN'S PACK IS READ WITH ITS answers.yaml: one that names what the model has not refuses the whole pack, in
// words; one that names nothing is taken; and a pack without the file is as before (every other test of this
// package reads one).
func TestAPluginsPackIsReadWithItsAnswers(t *testing.T) {
	with := func(text string) string {
		d := changed(t, "", "", "")
		if err := os.WriteFile(filepath.Join(d, "nina", "answers.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(d, "nina")
	}
	if _, err := ReadPack(with("whole:\n  RadioState: [degrees]\n")); err == nil || !strings.Contains(err.Error(), `answers.yaml: whole: RadioState has no float field "degrees"`) {
		t.Errorf("a pack whose answers.yaml names what the model has not: %v", err)
	}
	if p, err := ReadPack(with("whole: {}\nalways: {}\n")); err != nil || p.said.whole != nil || p.said.always != nil {
		t.Errorf("a pack whose answers.yaml names nothing: %v", err)
	}
}
