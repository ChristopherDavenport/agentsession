package agentsession

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ChristopherDavenport/openresponses"
)

// fixtures025 are the 0.25 conformance fixtures, each built natively by
// its function, as for fixtures022.
var fixtures025 = map[string]func(t *testing.T) *Session{
	"env-place": envPlaceFixture,
}

// writeFixtures025 writes the 0.25 fixtures.
func writeFixtures025(t *testing.T) {
	t.Helper()
	for name, build := range fixtures025 {
		var buf bytes.Buffer
		if err := Write(&buf, build(t)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("testdata", "sessions", name+".jsonl"), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// envPlaceMade is the place of a container built for the project, as
// agentworkspace RFC 0001's place statement example writes it.
const envPlaceMade = `{"isolation":{"source":"made","runtime":"runsc","user":"1000:1000","reach":"descendants"},` +
	`"network":{"source":"made","mode":"allow","hosts":["proxy.golang.org","registry.npmjs.org"]},` +
	`"files":{"source":"made","mounts":[{"path":"/work","access":"rw","role":"project"},` +
	`{"path":"/home/dev/.cache/go-build","access":"rw","role":"cache"},{"path":"/tmp","access":"rw","role":"tmp"}]},` +
	`"secrets":{"source":"made","names":["NPM_TOKEN"]},` +
	`"limits":{"source":"made","cpus":2,"memory_bytes":4294967296,"pids":512},` +
	`"ecosystems":[{"name":"go","source":"declared","detected":"go.mod",` +
	`"caches":[{"path":"/home/dev/go/pkg/mod","access":"ro","warm":true}],` +
	`"env":["GOFLAGS","GOMODCACHE"],"after_fetch":"go mod download"}],` +
	`"toolchains":[{"source":"observed","name":"go","version":"1.26.12"}],` +
	`"notes":[{"source":"made","text":"Module downloads go through the proxy."}]}`

// envPlaceNoNetwork is envPlaceMade after the person cut the network off:
// the same container, its place changed.
const envPlaceNoNetwork = `{"isolation":{"source":"made","runtime":"runsc","user":"1000:1000","reach":"descendants"},` +
	`"network":{"source":"made","mode":"none"},` +
	`"limits":{"source":"made","cpus":2,"memory_bytes":4294967296,"pids":512}}`

// envPlaceFixture builds the session env-place.jsonl holds (RFC 0001,
// env, since 0.25): a config, then an env whose workspace is a container
// and whose place is agentworkspace's example, a turn, then an env of
// the same container whose place says the network is cut off, and a
// turn. The workspace is the same in both, so the second env is not a
// substitution, though its place differs.
func envPlaceFixture(t *testing.T) *Session {
	t.Helper()
	s, must, say := fixtureSession(t, Header{ID: "01995b2a-0000-7000-8000-0000000000d1", CWD: "/work"}, "2026-12-13T09:00:00Z")
	must(&ConfigEntry{Model: "gpt-5", Instructions: ptr("Work in the project.")})
	env := func(place string) *EnvEntry {
		e := NewEnvEntry("/work")
		e.SetWorkspace(WorkspaceContainer, "sha256:7e9b1f0c3a2d4e5f60718293a4b5c6d7e8f9a0b1c2d3e4f5a6b7c8d9e0f1a2b3")
		e.Workspace.Instance = "b7c1d2e3f4a5"
		if err := e.SetPlace(json.RawMessage(place)); err != nil {
			t.Fatal(err)
		}
		return e
	}
	must(env(envPlaceMade))
	must(NewItemEntry(openresponses.UserText("Run the tests.")))
	say("resp_1", "Ran them; they pass.")
	must(env(envPlaceNoNetwork))
	must(NewItemEntry(openresponses.UserText("Check the module cache.")))
	say("resp_2", "The cache is warm.")
	return s
}

// TestEnvPlaceFixture reads the env-place fixture: both envs carry a
// place, the place in force is the second env's, and the place that
// differs with the same workspace makes no substitution.
func TestEnvPlaceFixture(t *testing.T) {
	checkBuilt(t, "env-place")
	s := loadFixture(t, "env-place")
	if err := s.VerifyRecords(s.Leaf()); err != nil {
		t.Fatalf("VerifyRecords: %v", err)
	}
	path := s.Path(s.Leaf())
	var envs []*EnvEntry
	for _, e := range path {
		if v, ok := e.(*EnvEntry); ok {
			envs = append(envs, v)
		}
	}
	if len(envs) != 2 {
		t.Fatalf("%d env entries, want 2", len(envs))
	}
	for i, e := range envs {
		if e.Place == nil {
			t.Errorf("env %d carries no place", i)
		}
	}
	if subs := Substitutions(path); len(subs) != 0 {
		t.Errorf("a place that differs with the same workspace is %d substitutions, want none", len(subs))
	}
	if env := EnvInForce(path); env == nil || !bytes.Equal(env.Place, envs[1].Place) {
		t.Errorf("the place in force is not the second env's")
	}
}
