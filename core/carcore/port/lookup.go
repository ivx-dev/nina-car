package port

import "google.golang.org/protobuf/reflect/protoreflect"

// Two reads that her host treats apart by what they answer, whatever they are called and whose they are (agentloop.go
// bindLookup): the one that explains a single thing from a table in the car, and the one that looks anything up outside
// of it. Both are read from the plugin's own manifest and model: no tool and no plugin is named here.

// explained: a reply says with this field, a yes or no of its own, whether the plugin's table explains what was asked.
const explained = "explained"

// Explains: the field of its request that names the one thing this read explains ("" it is no such read): its one
// required field, where its reply says whether that is explained.
func (t *Tool) Explains() string {
	if t.Op.Reply == nil {
		return ""
	}
	if f := t.Op.Reply.Fields().ByName(explained); !t.Read || f == nil || f.Kind() != protoreflect.BoolKind || f.IsList() {
		return ""
	}
	return t.needs()
}

// Seeks: the field of its request that says what is looked up ("" it is no such read): the one required field of a read
// that answers anything (Asked: it is about what is said of the world).
func (t *Tool) Seeks() string {
	if !t.Read || !t.Asked {
		return ""
	}
	return t.needs()
}

// needs: the one required field of its request, words; "": none, several, or no words.
func (t *Tool) needs() string {
	one := ""
	for name, says := range t.fields {
		if !says.Required {
			continue
		}
		f := t.Op.Request.Fields().ByName(protoreflect.Name(name))
		if one != "" || f == nil || f.IsList() || f.Kind() != protoreflect.StringKind {
			return ""
		}
		one = name
	}
	return one
}
