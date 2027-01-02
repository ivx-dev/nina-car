package port

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// THE TWO READS OF A LOOKUP ARE KNOWN BY THEIR OWN MANIFEST: one that explains a single thing, one that looks anything up.
// CONTROLS: the same reads with two required fields, as a deed, about something else, or with no word of an explanation.
func TestAReadThatExplainsAndOneThatLooksUpAreFoundByTheirManifest(t *testing.T) {
	str, yes := descriptorpb.FieldDescriptorProto_TYPE_STRING, descriptorpb.FieldDescriptorProto_TYPE_BOOL
	message := func(name string, fields ...any) *descriptorpb.DescriptorProto {
		m := &descriptorpb.DescriptorProto{Name: proto.String(name)}
		for i := 0; i < len(fields); i += 2 {
			typ := fields[i+1].(descriptorpb.FieldDescriptorProto_Type)
			m.Field = append(m.Field, &descriptorpb.FieldDescriptorProto{Name: proto.String(fields[i].(string)), Number: proto.Int32(int32(i/2 + 1)),
				Type: &typ, Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()})
		}
		return m
	}
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{Name: proto.String("lookup.proto"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{message("Which", "part", str, "lang", str), message("Row", "present", yes, "explained", yes),
			message("Words", "explained", str), message("Found", "text", str)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	op := func(reply string) Op {
		return Op{Request: file.Messages().ByName("Which"), Reply: file.Messages().ByName(protoreflect.Name(reply))}
	}
	one, two := map[string]fieldSays{"part": {Required: true}, "lang": {}}, map[string]fieldSays{"part": {Required: true}, "lang": {Required: true}}
	for name, x := range map[string]struct {
		tool            Tool
		explains, seeks string
	}{
		"the table":                       {Tool{Op: op("Row"), Read: true, About: "information", fields: one}, "part", ""},
		"the world":                       {Tool{Op: op("Found"), Read: true, Asked: true, About: "statement", fields: one}, "", "part"},
		"CONTROL: two things":             {Tool{Op: op("Row"), Read: true, fields: two}, "", ""},
		"CONTROL: the world, two things":  {Tool{Op: op("Found"), Read: true, Asked: true, fields: two}, "", ""},
		"CONTROL: a deed":                 {Tool{Op: op("Row"), fields: one}, "", ""},
		"CONTROL: explained is its words": {Tool{Op: op("Words"), Read: true, fields: one}, "", ""},
		"CONTROL: about something else":   {Tool{Op: op("Found"), Read: true, About: "document", fields: one}, "", ""},
	} {
		if e, s := x.tool.Explains(), x.tool.Seeks(); e != x.explains || s != x.seeks {
			t.Errorf("%s: explains %q, seeks %q, want %q and %q", name, e, s, x.explains, x.seeks)
		}
	}
}

// Of the installed packages in CAR_PLUGIN_DIRS, the diagnostics' one read of a code explains, and none looks the world up
// (the web's plugin is not among them).
func TestTheShippedPluginsReadsOfALookup(t *testing.T) {
	dirs := os.Getenv("CAR_PLUGIN_DIRS")
	if dirs == "" {
		t.Skip("needs CAR_PLUGIN_DIRS: installed packages")
	}
	var found []string
	for _, d := range strings.Split(dirs, ":") {
		pack, err := ReadPack(filepath.Join(d, "nina"))
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range pack.Tools {
			if x.Explains()+x.Seeks() != "" {
				found = append(found, x.Name+" "+x.Explains()+"/"+x.Seeks())
			}
		}
	}
	if got := strings.Join(found, ", "); got != "diagnostics_explain code/" {
		t.Errorf("found: %s", got)
	}
}
