package agentsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

// placeFixture is a place statement as agentworkspace RFC 0001 writes
// it, compact so that a written copy can be compared byte for byte. It
// carries a member the format does not define beside the defined ones,
// inside notes and at the top, in a key order a rewriter would not pick.
const placeFixture = `{"notes":{"items":[{"source":"declared","text":"x"}],"x:acme":{"k":[1,2.50,"c"]}},"isolation":{"source":"made","runtime":"runc","user":"u"},"x:future":true}`

// TestEnvPlaceRoundTrip: an env entry's place member is read as a JSON
// object and written back byte for byte, unknown members inside it
// included; an entry without one writes none.
func TestEnvPlaceRoundTrip(t *testing.T) {
	const head = `"type":"env","id":"x","parent":null,"ts":"2026-09-17T16:00:01Z","cwd":"/w","workspace":{"kind":"container","ref":"sha256:ab"}`
	for _, tt := range []struct {
		name, place string
	}{
		{"absent", ""},
		{"object", `{"isolation":{"source":"made","runtime":"runc"}}`},
		{"unknown members", placeFixture},
		{"empty object", `{}`},
	} {
		line := `{` + head
		if tt.place != "" {
			line += `,"place":` + tt.place
		}
		line += `}`
		e, err := UnmarshalEntry([]byte(line))
		if err != nil {
			t.Fatalf("%s: read: %v", tt.name, err)
		}
		env := e.(*EnvEntry)
		if (env.Place != nil) != (tt.place != "") {
			t.Errorf("%s: Place = %s, want set %v", tt.name, env.Place, tt.place != "")
		}
		if _, kept := env.Unknown["place"]; kept {
			t.Errorf("%s: place kept as an unknown member, want typed", tt.name)
		}
		if tt.place != "" && string(env.Place) != tt.place {
			t.Errorf("%s: read as %s, want %s", tt.name, env.Place, tt.place)
		}
		back, err := MarshalEntry(env)
		if err != nil {
			t.Fatalf("%s: write: %v", tt.name, err)
		}
		got, ok := members(t, back)["place"]
		if ok != (tt.place != "") {
			t.Errorf("%s: written as %s, place present %v", tt.name, back, ok)
			continue
		}
		if ok && string(got) != tt.place {
			t.Errorf("%s: written place %s, want %s byte for byte", tt.name, got, tt.place)
		}
	}
}

// TestEnvPlaceForm: a place that is not a JSON object is a member the
// reader does not know, kept as written, and an append refuses it with
// ErrPlaceForm; an object is typed and is appended.
func TestEnvPlaceForm(t *testing.T) {
	for _, tt := range []struct {
		name, place string
		typed       bool
	}{
		{"object", `{"a":1}`, true},
		{"array", `[1]`, false},
		{"string", `"text"`, false},
		{"null", `null`, false},
		{"number", `2`, false},
	} {
		line := `{"type":"env","id":"x","parent":null,"ts":"2026-09-17T16:00:01Z","cwd":"/w","place":` + tt.place + `}`
		e, err := UnmarshalEntry([]byte(line))
		if err != nil {
			t.Fatalf("%s: read: %v", tt.name, err)
		}
		env := e.(*EnvEntry)
		_, kept := env.Unknown["place"]
		if kept == tt.typed || (env.Place != nil) != tt.typed {
			t.Errorf("%s: kept %v, Place %s, want typed %v", tt.name, kept, env.Place, tt.typed)
		}
		back, err := MarshalEntry(env)
		if err != nil {
			t.Fatalf("%s: write: %v", tt.name, err)
		}
		if !sameJSON(t, members(t, back)["place"], []byte(tt.place)) {
			t.Errorf("%s: written back as %s", tt.name, back)
		}
		cp := *env
		cp.ID, cp.Parent = "", ""
		_, err = New(Header{ID: "w"}).Append(&cp)
		switch {
		case tt.typed && err != nil:
			t.Errorf("%s: append: %v", tt.name, err)
		case !tt.typed && !errors.Is(err, ErrPlaceForm):
			t.Errorf("%s: append = %v, want ErrPlaceForm", tt.name, err)
		}
	}
}

// TestSetPlace: SetPlace takes a JSON object, refuses anything else
// and leaves the entry as it was, and replaces a place held as written.
func TestSetPlace(t *testing.T) {
	e := NewEnvEntry("/w")
	for _, bad := range []string{``, `[]`, `"x"`, `null`, `{`} {
		if err := e.SetPlace(json.RawMessage(bad)); !errors.Is(err, ErrPlaceForm) {
			t.Errorf("SetPlace(%q) = %v, want ErrPlaceForm", bad, err)
		}
		if e.Place != nil {
			t.Errorf("SetPlace(%q) left Place %s", bad, e.Place)
		}
	}
	e.Unknown = map[string]json.RawMessage{"place": json.RawMessage(`[1]`)}
	if err := e.SetPlace(json.RawMessage(`{"a":1}`)); err != nil {
		t.Fatalf("SetPlace: %v", err)
	}
	if _, ok := e.Unknown["place"]; ok {
		t.Errorf("SetPlace kept the member held as written: %v", e.Unknown)
	}
	if string(e.Place) != `{"a":1}` {
		t.Errorf("Place = %s", e.Place)
	}
	if _, err := New(Header{ID: "w"}).Append(e); err != nil {
		t.Errorf("Append after SetPlace: %v", err)
	}
}

// TestEnvPlaceNotCompared: a place that differs from the one in force
// is not a substitution while workspace is the same, and a change of
// workspace is one whatever place it comes with.
func TestEnvPlaceNotCompared(t *testing.T) {
	container := func() *Workspace { return &Workspace{Kind: WorkspaceContainer, Ref: "sha256:ab"} }
	for _, tt := range []struct {
		name           string
		wsB            *Workspace
		placeA, placeB json.RawMessage
		subs           int
	}{
		{"place differs", container(), json.RawMessage(`{"limits":{"cpus":2}}`), json.RawMessage(`{"limits":{"cpus":4}}`), 0},
		{"place appears", container(), nil, json.RawMessage(`{"notes":{}}`), 0},
		{"place goes", container(), json.RawMessage(`{}`), nil, 0},
		{"workspace moves", &Workspace{Kind: WorkspaceLocal, Host: "laptop"}, json.RawMessage(`{}`), json.RawMessage(`{}`), 1},
		{"workspace moves and place differs", &Workspace{Kind: WorkspaceLocal, Host: "laptop"}, json.RawMessage(`{}`), json.RawMessage(`{"a":1}`), 1},
	} {
		a := &EnvEntry{CWD: "/w", Workspace: container(), Place: tt.placeA}
		b := &EnvEntry{CWD: "/w", Workspace: tt.wsB, Place: tt.placeB}
		if got := Substitutions([]Entry{a, &ResponseEntry{}, b}); len(got) != tt.subs {
			t.Errorf("%s: %d substitutions, want %d", tt.name, len(got), tt.subs)
		}
		if tt.subs == 0 && !SameWorkspace(a.Workspace, b.Workspace) {
			t.Errorf("%s: workspaces differ", tt.name)
		}
	}
}

// TestEnvPlaceSurvivesAFile: a place set on an env entry is hashed with
// the entry, written to a file and read back, and the file verifies. A
// file holds each entry in the canonical form its hash is taken over,
// keys sorted and numbers in their canonical spelling, so the place is
// compared in that form; the single-entry round trip above keeps the
// bytes as written.
func TestEnvPlaceSurvivesAFile(t *testing.T) {
	s := New(Header{ID: "w"})
	e := NewEnvEntry("/w")
	e.SetWorkspace(WorkspaceContainer, "sha256:ab")
	if err := e.SetPlace(json.RawMessage(placeFixture)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(e); err != nil {
		t.Fatalf("Append: %v", err)
	}
	var buf bytes.Buffer
	if err := Write(&buf, s); err != nil {
		t.Fatalf("Write: %v", err)
	}
	back, err := Read(&buf)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	env := back.Entries()[0].(*EnvEntry)
	if !sameJSON(t, env.Place, []byte(placeFixture)) {
		t.Errorf("read back place %s, want %s", env.Place, placeFixture)
	}
	if err := back.VerifyRecords(back.Leaf()); err != nil {
		t.Errorf("VerifyRecords: %v", err)
	}
}
