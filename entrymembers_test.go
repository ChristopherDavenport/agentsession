package agentsession

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ChristopherDavenport/agentsession/internal/jcs"
	"github.com/ChristopherDavenport/openresponses"
)

// TestEveryEntryMemberSurvivesARoundTrip is the guard the pinned member
// needed and did not have. Several entry types decode through a
// hand-written member list rather than through the struct, and
// jsonx.Keys derives the known-member set by reflection over the
// struct: the moment a field is added it stops being captured into
// EntryBase.Unknown, so a decoder that does not mention it drops it in
// silence. Nothing else in the suite sees that — TestRoundTripFixtures
// only covers members a fixture happens to carry.
//
// So: populate every member field on every entry type, write it, read
// it back, write it again, and require every member to come back with
// the value it went out with. A key that survives holding its zero value
// is a loss as much as a key that is dropped. The types are the ones
// UnmarshalEntry decodes, so a new type is covered without being listed,
// and a field decoded by hand under json:"-" is found by its member tag.
// It needs no discipline from whoever adds the next member or type.
// Every entry also carries redacted, the body member any entry may
// carry that EntryBase holds unexported, as a position and a range.
func TestEveryEntryMemberSurvivesARoundTrip(t *testing.T) {
	names := make([]string, 0, len(coreEntries))
	for name := range coreEntries {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		e := coreEntries[name]()
		typ := reflect.TypeOf(e).Elem()
		t.Run(typ.Name(), func(t *testing.T) {
			for _, variant := range entryVariants(e) {
				v := reflect.New(typ)
				fillStruct(t, v.Elem())
				entry := v.Interface().(Entry)
				base := entry.Base()
				base.ID = "e1"
				base.Parent = "p1"
				base.Timestamp = fixedTime
				base.Unknown = nil
				variant.set(entry)
				spans := []Span{{1, 1}, {3, 5}}
				if err := SetRedacted(entry, spans); err != nil {
					t.Fatal(err)
				}

				// The wire form is built from the struct rather than
				// taken from MarshalEntry, so that it carries every
				// declared member even when the encoder would leave
				// one out. That is what makes this see an encoder
				// that drops a member as well as a decoder that does.
				data := wireForm(t, entry)
				back, err := UnmarshalEntry(data)
				if err != nil {
					t.Fatalf("%s: unmarshal %s: %v", variant.name, data, err)
				}
				// The wire form holds only declared members, so nothing
				// should be kept as read: a kept member here is one the
				// codec did not reproduce, which restoring would hide.
				if kept := back.Base().kept; len(kept) > 0 {
					for k := range kept {
						t.Errorf("%s: member %q was not reproduced by the codec and was kept as read", variant.name, k)
					}
					back.Base().kept = nil
				}
				again, err := MarshalEntry(back)
				if err != nil {
					t.Fatalf("%s: re-marshal: %v", variant.name, err)
				}
				wrote, read := members(t, data), members(t, again)
				for key, w := range wrote {
					r, ok := read[key]
					if !ok {
						t.Errorf("%s: member %q was dropped on the round trip.\nwrote:     %s\nread back: %s",
							variant.name, key, data, again)
						continue
					}
					if key == "ts" {
						continue // one spelling on the wire; compared as an instant below
					}
					if !sameJSON(t, w, r) {
						t.Errorf("%s: member %q changed on the round trip.\nwrote:     %s\nread back: %s",
							variant.name, key, w, r)
					}
				}
				if !back.Base().Timestamp.Equal(fixedTime) {
					t.Errorf("%s: ts changed on the round trip: %v", variant.name, back.Base().Timestamp)
				}
				if got, ok := RedactedOf(back); !ok || !slices.Equal(got, spans) {
					t.Errorf("%s: redacted read back as %v %v, want %v", variant.name, got, ok, spans)
				}
				if u := back.Base().Unknown; len(u) > 0 {
					t.Errorf("%s: declared members parked in Unknown: %v", variant.name, u)
				}
			}
		})
	}
}

// variant is a shape an entry type has to be tested in, for the types
// whose encoding depends on a discriminator.
type variant struct {
	name string
	set  func(Entry)
}

func entryVariants(e Entry) []variant {
	if _, ok := e.(*RunEntry); ok {
		// A run's encoder writes one of two member lists by phase, so
		// both have to be exercised.
		return []variant{
			{"start", func(e Entry) { e.(*RunEntry).Phase = RunStart }},
			{"end", func(e Entry) { e.(*RunEntry).Phase = RunEnd }},
		}
	}
	if _, ok := e.(*LinkEntry); ok {
		// A link's target is judged_by's, its callee members are
		// subsession's and peer's, and its spawn_id subsession's alone,
		// so each relation has to be exercised with the members it
		// defines.
		return []variant{
			{"judged_by", func(e Entry) {
				l := e.(*LinkEntry)
				l.Rel, l.URL, l.Task, l.Context, l.Cancel, l.SpawnID = RelJudgedBy, "", "", "", "", ""
			}},
			{"peer", func(e Entry) {
				l := e.(*LinkEntry)
				l.Rel, l.Target, l.Cancel, l.SpawnID = RelPeer, "", "", ""
			}},

			{"cancel notice", func(e Entry) {
				// A cancel notice's target names the link it is about.
				e.(*LinkEntry).Rel = RelSubsession
			}},
		}
	}
	if _, ok := e.(*ItemEntry); ok {
		// failed is defined on an output's entry alone, so it is
		// exercised on one, and left off any other item; an
		// instructions_part on a message's alone, so the other way,
		// in each of its two forms.
		return []variant{
			{"output", func(e Entry) {
				e.(*ItemEntry).Item = openresponses.NewFunctionCallOutput("call_1", "Error: failed")
				e.(*ItemEntry).InstructionsPart, e.(*ItemEntry).InstructionsLayers = nil, nil
				e.(*ItemEntry).Late.Status = LateCompleted
			}},
			{"message", func(e Entry) {
				it := e.(*ItemEntry)
				it.Failed, it.InstructionsLayers, it.Interim, it.Late = false, nil, nil, nil
			}},
			{"message, layers", func(e Entry) {
				// A list names each layer once, which the filler's
				// repeated values would not.
				it := e.(*ItemEntry)
				it.Failed, it.InstructionsPart, it.Interim, it.Late = false, nil, nil, nil
				for i := range it.InstructionsLayers {
					it.InstructionsLayers[i].ID += strconv.Itoa(i)
				}
			}},
		}
	}
	if _, ok := e.(*QueuedEntry); ok {
		// instructions_part, since 0.21, in each of its two forms.
		return []variant{
			{"layer", func(e Entry) { e.(*QueuedEntry).InstructionsLayers = nil }},
			{"layers", func(e Entry) {
				q := e.(*QueuedEntry)
				q.InstructionsPart = nil
				for i := range q.InstructionsLayers {
					q.InstructionsLayers[i].ID += strconv.Itoa(i)
				}
			}},
		}
	}
	if _, ok := e.(*ResultEntry); ok {
		// A result's item is its call's output.
		return []variant{{"output", func(e Entry) {
			r := e.(*ResultEntry)
			r.Item = openresponses.NewFunctionCallOutput(r.CallID, "Error: failed")
		}}}
	}
	return []variant{{"default", func(Entry) {}}}
}

// wireForm renders entry as a JSON object carrying the envelope and
// every member its struct declares, marshalling each field on its own
// so the type's own MarshalJSON cannot decide the member set.
func wireForm(t *testing.T, entry Entry) []byte {
	t.Helper()
	obj := map[string]json.RawMessage{
		"type":   mustJSON(t, entry.EntryType()),
		"id":     mustJSON(t, entry.Base().ID),
		"parent": mustJSON(t, entry.Base().Parent),
		"ts":     mustJSON(t, entry.Base().Timestamp),
	}
	v := reflect.ValueOf(entry).Elem()
	typ := v.Type()
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.Anonymous {
			continue
		}
		name, ok := memberName(f)
		if !ok {
			continue
		}
		if f.Tag.Get("json") == "-" && v.Field(i).IsZero() {
			// A member decoded by hand is left out when empty, and a
			// variant empties the ones its discriminator does not
			// define.
			continue
		}
		obj[name] = mustJSON(t, v.Field(i).Interface())
	}
	if spans, ok := RedactedOf(entry); ok {
		obj["redacted"] = mustJSON(t, spans)
	}
	return mustJSON(t, obj)
}

// memberName is the wire member a field carries: its json name, or for
// a field decoded by hand under json:"-", its member tag.
func memberName(f reflect.StructField) (string, bool) {
	tag := f.Tag.Get("json")
	if tag == "-" {
		m := f.Tag.Get("member")
		return m, m != ""
	}
	name, _, _ := strings.Cut(tag, ",")
	if name == "" {
		name = f.Name
	}
	return name, true
}

// sameJSON compares two JSON values by their canonical form.
func sameJSON(t *testing.T, a, b json.RawMessage) bool {
	t.Helper()
	ca, err := jcs.Transform(a)
	if err != nil {
		t.Fatalf("canonicalise %s: %v", a, err)
	}
	cb, err := jcs.Transform(b)
	if err != nil {
		t.Fatalf("canonicalise %s: %v", b, err)
	}
	return bytes.Equal(ca, cb)
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %T: %v", v, err)
	}
	return data
}

func members(t *testing.T, data []byte) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("decode members of %s: %v", data, err)
	}
	return m
}

// fillStruct sets every exported field to a non-zero value, so that
// every member the type declares reaches the wire.
func fillStruct(t *testing.T, v reflect.Value) {
	t.Helper()
	typ := v.Type()
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if _, ok := memberName(f); !v.Field(i).CanSet() || !ok {
			continue
		}
		if f.Anonymous && f.Type == reflect.TypeOf(EntryBase{}) {
			continue // the envelope is set by the caller
		}
		fillValue(t, v.Field(i), f.Name)
	}
}

var (
	itemType = reflect.TypeOf((*openresponses.Item)(nil)).Elem()
	toolType = reflect.TypeOf((*openresponses.Tool)(nil)).Elem()
	timeType = reflect.TypeOf(time.Time{})
	rawType  = reflect.TypeOf(json.RawMessage(nil))
)

func fillValue(t *testing.T, v reflect.Value, name string) {
	t.Helper()
	switch {
	case v.Type() == itemType:
		v.Set(reflect.ValueOf(openresponses.UserMessage(&openresponses.InputText{Text: name})))
		return
	case v.Type() == toolType:
		v.Set(reflect.ValueOf(openresponses.NewFunctionTool(name, "v1", nil)))
		return
	case v.Type() == timeType:
		v.Set(reflect.ValueOf(fixedTime))
		return
	case v.Type() == rawType:
		v.Set(reflect.ValueOf(json.RawMessage(`{"k":1}`)))
		return
	case v.Type() == reflect.TypeOf([]Checkout(nil)):
		// Two checkouts at paths of their own, the one form a reader
		// takes for a list, every member filled.
		list := make([]Checkout, 2)
		for i := range list {
			fillStruct(t, reflect.ValueOf(&list[i]).Elem())
			list[i].Path = fmt.Sprintf("%s%d", name, i)
		}
		v.Set(reflect.ValueOf(list))
		return
	case v.Type() == reflect.TypeOf([]OmitOutputGroup(nil)):
		// Groups of two texts listing entries no other group lists, the
		// one form a reader takes for them.
		v.Set(reflect.ValueOf([]OmitOutputGroup{{Text: name + "0", Items: []string{name + "0a", name + "0b"}}, {Text: name + "1", Items: []string{name + "1a"}}}))
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(fillString(name))
	case reflect.Int, reflect.Int64:
		v.SetInt(7)
	case reflect.Float64:
		v.SetFloat(0.5)
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Pointer:
		p := reflect.New(v.Type().Elem())
		fillValue(t, p.Elem(), name)
		v.Set(p)
	case reflect.Slice:
		// Two elements, so a codec that keeps only the first is seen.
		s := reflect.MakeSlice(v.Type(), 0, 2)
		for i := range 2 {
			el := reflect.New(v.Type().Elem())
			fillValue(t, el.Elem(), fmt.Sprintf("%s%d", name, i))
			s = reflect.Append(s, el.Elem())
		}
		v.Set(s)
	case reflect.Map:
		m := reflect.MakeMap(v.Type())
		key := reflect.New(v.Type().Key())
		fillValue(t, key.Elem(), name)
		val := reflect.New(v.Type().Elem())
		fillValue(t, val.Elem(), name)
		m.SetMapIndex(key.Elem(), val.Elem())
		v.Set(m)
	case reflect.Struct:
		fillStruct(t, v)
	case reflect.Interface:
		if v.Type().NumMethod() == 0 {
			// An Extra value: a string decodes back as itself.
			v.Set(reflect.ValueOf(fillString(name)))
			return
		}
		t.Fatalf("fillValue: no filler for interface field %s (%s)", name, v.Type())
	default:
		t.Fatalf("fillValue: no filler for field %s of kind %s", name, v.Kind())
	}
}

// fillString returns a value the entry validators accept, since an
// entry that will not marshal cannot be round-tripped.
func fillString(name string) string {
	switch name {
	case "Rel":
		return RelJudgedBy // the relation a link's target is defined for
	case "Cancel":
		return CancelSent // the one value a link's cancel is defined with
	case "Phase":
		return RunStart // overridden per variant
	case "Verdict":
		return VerdictReject
	case "Mode":
		return ModeSteer
	case "Status":
		return string(openresponses.ResponseStatusCompleted)
	}
	return name
}
