# agentsession

[![Go Reference](https://pkg.go.dev/badge/github.com/ChristopherDavenport/agentsession.svg)](https://pkg.go.dev/github.com/ChristopherDavenport/agentsession)
[![CI](https://github.com/ChristopherDavenport/agentsession/actions/workflows/ci.yml/badge.svg)](https://github.com/ChristopherDavenport/agentsession/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

The reference Go implementation of the
[Agent Session Format](docs/rfcs/0001-agent-session-format.md): an
append-only, tree-structured JSONL record of one agent session whose
conversation payloads are [Open Responses](https://www.openresponses.org)
items. One file holds what the model was sent, what it returned, what
tools did, how the configuration changed, where the conversation
branched, and what happened afterwards.

- **Lossless.** Items are stored as the wire carried them, reasoning
  and extension types included. Anything a reader does not understand
  is written back byte for byte.
- **Replayable.** Every model call can be rebuilt from the path to its
  entry: settings, items, compaction. A recorded `request_hash` (RFC
  8785 canonical JSON, SHA-256) lets a reader check its work.
- **Resumable.** Run, dispatch and decision entries record what
  happened around the conversation. For every call without an output,
  the path says whether it was never started, was in flight when the
  record stopped, or is waiting on an answer, in any file whose header
  promises those entries are written.
- **Append-only and crash-tolerant.** A session file is always a valid
  prefix of the run; a line cut short by a crash is reported and
  skipped.
- **Content-addressed.** An entry's `id` is the hash of its envelope
  over the hash of its body, and `parent` is a hash, so a file verifies
  itself line by line, a leaf commits to its whole path, and two
  sessions that share history share the same entries. A session that
  continues from a point in another names that point as its `base` and
  opens with the path to it.
- **Tree-shaped context, DAG-shaped provenance.** Branching creates
  children of an earlier entry in the same file, and a context is built
  by walking one parent. Abandoned branches stay, because they are
  preference data. Convergence — a subagent's result coming back, a
  branch merged in — is recorded beside that tree in `parents`, which
  says where work came from and never widens the walk.
- **Exportable.** One ATIF v1.8 document per root-to-leaf path, with
  the raw items in the extras, redaction at export and media spilled
  beside the documents.

The root module depends on
[`openresponses`](https://github.com/ChristopherDavenport/openresponses)
and the standard library alone. Requires Go 1.25; the `sqlite` and
`otel` modules require Go 1.26, as their dependencies do. The library is
pre-1.0: minor versions may change the API, and
[CHANGELOG.md](CHANGELOG.md) records every break.

## Install

```sh
go get github.com/ChristopherDavenport/agentsession
```

## Recording a session

```go
store, err := jsonl.Open(filepath.Join(home, ".agent", "sessions"))
sess, err := store.Create(ctx, agentsession.Header{
    CWD:     cwd,
    Harness: &agentsession.Harness{Name: "my-agent", Version: "1.0"},
})
id := sess.ID()

// The first entry on a root is a config with the full settings.
cfg, err := agentsession.ConfigFromRequest(openresponses.Request{
    Model: "gpt-5", Instructions: "Be brief.", Tools: tools,
})
store.Append(ctx, id, cfg)
store.Append(ctx, id, agentsession.NewItemEntry(openresponses.UserText("What is 2+2?")))

// Build the request from the tree, send it, record what came back.
c, err := sess.Context()
req, err := c.Request()                 // store: false, no previous_response_id
start := time.Now()
resp, err := client.Create(ctx, req)
_, err = agentsession.RecordResponse(ctx, store, id, req, resp, time.Since(start))
```

`RecordResponse` appends the output items and the response entry with
the hash of the request it was given. Every append becomes the leaf.
`sess.Branch(entryID)` moves the leaf so the next append forks in
place, and appending `sess.MarkLeaf()` makes that choice durable, so a
reopened session resumes from it rather than from the last line;
`sess.ResetLeaf()` starts a new root. `sess.Compact(firstKept,
summary)` and `sess.SummarizeBranch(from, summary)` build the entries
that fold context down or carry it across a branch switch; a caller
that split the request input at an index, or kept its last n items,
uses `sess.CompactFrom(i, summary)` or `sess.CompactKeeping(n, summary)`
instead of mapping the index to an entry ID itself. `Context.ItemEntries`
is the mapping, aligned with `Context.Items`.
`sess.Verify(responseEntryID)` rebuilds the request and checks the
hash; it returns `ErrNoHash` when the response recorded none, so nil
means the request was checked and not that there was nothing to check.
A fold that keeps an item verbatim from before `first_kept` records it
on the compaction's `Pinned`, and the context algorithm places those
items immediately after the summary, which is where the request that
was sent had them.

`agentsession.OutputEntries(path, resp)` is the rule for finding a
response's own output items, over a path the caller already holds. It
is what `RequestContext` removes; a reader that instead serves those
items — replaying a recorded call, say — calls the same function, so
the two cannot drift into rebuilding different requests from one file.

A harness that composes its instructions from several layers records
them as parts, so a change to one layer costs that layer and not the
whole prompt:

```go
parts := []agentsession.InstructionPart{
    {ID: "product", Source: "product", Text: productPrompt},
    {ID: "agentsmd", Source: "agentsmd", Text: agentsmd.Render(res.Files)},
    {ID: "agentmemory", Source: "agentmemory", Text: block},
}
cfg, err := agentsession.ConfigFromRequestParts(req, parts...) // the first entry on a root
// ... later, when a layer re-renders ...
if delta := c.Settings.InstructionsDelta(parts); delta != nil {
    delta.InstructionsOmitted = omitted   // what was considered and left out
    store.Append(ctx, id, delta)
}
```

`InstructionsDelta` writes the whole ordered list of IDs with the text
of the parts that moved and a hash for the parts that did not, and
returns nil when nothing moved. `Settings.Instructions` is always the
parts joined with a blank line, so a reader that does not care about
the composition sees the string it always saw. `agentsession.Continue(ctx, store, id, summary)` rolls a session
that has outgrown its file into a successor that starts from the old
leaf's settings, and marks the old one superseded so a `Current`
listing shows only the successor.

A harness that runs the loop records the lifecycle around it. The
header's `Records` lists the record entry types the writer promises
to write whenever their event occurs, so a reader may take their
absence as the event not having happened; a converter over a native
log that has no such record leaves it empty.

```go
sess, err := store.Create(ctx, agentsession.Header{Records: agentsession.AllRecords})
store.Append(ctx, id, agentsession.NewRunStart("run-1", agentsession.SourceInput, "cron:nightly"))
// ... the request, the response with its function calls ...
store.Append(ctx, id, agentsession.NewDecision("call_1", callEntryID, agentsession.VerdictHold, agentsession.ByPolicy).
    WithReason("destructive; needs approval"))
store.Append(ctx, id, agentsession.NewDispatch("call_2", otherCallEntryID)) // synced before the tool runs
end, err := sess.EndRun(agentsession.ReasonInputRequired, "")           // pending computed from the path
store.Append(ctx, id, end)
```

An input a harness accepts while a run is in flight, a steer or a
follow-up, is recorded before it is acted on:

```go
q := agentsession.NewQueued(item, agentsession.ModeSteer).
    WithTrigger("human", "slack:1758412800.0002", "gateway")
store.Append(ctx, id, q)                 // the gateway can answer 202
// ... when the loop can take it ...
store.Append(ctx, id, q.Drain())         // the item, its source and queued_from
```

`sess.PendingQueued(leaf)` lists the inputs that have neither been
appended nor been closed by the end of the run they were queued into,
which is the inbox a restarted harness drains.

On resume, `sess.PendingCalls(leaf)` lists the calls without an
output and `Call.State(header)` says what the path knows about each.
A run's end reason is a shape of its segment and of the path the
segment ends: `ComputeReason` recomputes it and `Run.Verify` checks a
written one against it. A run that answers a held call and ends
without calling the model again, which is what a refusal and a
terminating resume are, reads as `stopped`.

Both file stores guard a session against a second writing process and
report `agentsession.ErrSessionLocked`, the one sentinel for that
condition, so a host written against the `Store` interface tells a
session another process holds from a store that is broken without
knowing which store it was given. `jsonl.WithReadOnly` and
`sqlite.WithReadOnly` open a store that takes no lock and refuses
every write with `agentsession.ErrReadOnly`, which is how a session
is read while an agent is writing it.

## Reading one

```go
f, _ := os.Open("session.jsonl")
sess, err := agentsession.Read(f)
if t := sess.Truncated(); t != nil {
    log.Printf("last line was cut short: %v", t) // the prefix loaded
}
for _, e := range sess.Entries() {
    switch v := e.(type) {
    case *agentsession.ItemEntry:
        fmt.Println(v.Item.ItemType())
    case *agentsession.UnknownEntry:
        fmt.Println("extension", v.Type) // re-emitted verbatim by Write
    }
}
```

## Reaching one over HTTP

Package `remote` is RFC 0003, the store protocol: a server over any
store the library offers, and a client that is the library's `Store`,
`Writer`, `Reader`, `Follower` and `RefStore` through it.

```go
// principalOf is the program's func(*http.Request) (remote.Principal, error):
// its tokens, a client certificate, a proxy's word.
h := remote.NewHandler(store,
    remote.WithAuthenticator(principalOf),
    remote.WithChallenge(`Bearer realm="sessions"`), // sent on every 401
)
defer h.Close()
go http.ListenAndServe(addr, h) // over TLS where anyone else can reach it

c, _ := remote.Dial("https://"+addr, remote.WithHTTPClient(&http.Client{
    Transport: credentials, // the program's RoundTripper, adding what principalOf reads
}))
defer c.Close() // lets its leases go
s, _ := c.Create(ctx, agentsession.Header{})        // leased from its first instant
c.Append(ctx, s.ID(), agentsession.NewItemEntry(item)) // under the lease's fencing token
for ch, err := range c.Follow(ctx, s.ID(), "") {
    // a Snapshot, then each change, every entry verified by its hash
}
```

The package ships no authentication. It names the scope each route
needs (`read`, `write`, `refs`, `exchange`, `admin`) and refuses a
principal without it; the program resolves who a request is from, a
`remote.Principal` and its scopes, and with no authenticator the handler
refuses every request. The program names the `WWW-Authenticate`
challenge a 401 carries with `remote.WithChallenge`; without it none is
sent. The client sends what its HTTP client adds.

A writer holds a session by a lease, which the client renews until it
lets it go: another writer is refused the session while it holds, and
one whose lease was taken is refused by its fencing token, however late
its write arrives. The session the client hands out is its own, kept up
to date with its appends; moving its leaf steers the next append, which
moves the server's head with it. Every client following a session
shares one follower of it; one that falls behind is cut and resumes
where it stopped.

A local-first writer records into its own `cas` store, with no network
in its loop, and pushes to a server that holds the session as a mirror,
which followers read:

```go
local, _ := cas.Open(dir)
// ... the harness records into local ...
x, err := remote.Push(ctx, local, c, id, cas.PushOptions{Expected: lastHead})
```

A push asks the server which objects of the session it lacks, uploads
those and posts the session's closure, which the server admits as RFC
0002's exchange does: the log merged as a set, the head moved by
compare-and-swap from the head expected. With `Handover` the server
becomes the record and the local store a mirror; `DeclareRecord` makes
the server the record for a mirror whose writer died, and `TakeBack`
gives the session back to a client store: it fetches what the server's
writers added, hands the server's record over at that head, and
declares the local store the record. Objects and exchange need a store
with object spaces and marks (`cas`), and the `exchange` scope.

The reads beyond a follow: `Log`, the session's records after a cursor,
each with the head after it and whether it is committed, from which a
follow resumes; with durable, and `FollowCommitted`, only what is
committed, which the server commits first where it holds the writer
(both need a store that keeps a log of records, `cas`); `Path`, the
entries from the root to a leaf, verified envelope by envelope, whole,
envelopes alone, or shallow (`since-fold`: only the contents the newest
compaction kept, which rebuilds the request at the leaf, and `Lacks`
names the rest); `FollowRef`, a ref's target as it moves; and `Fetch`, a
session read from the server's committed log into a local `cas` store.
A follow's snapshot carries entries up to the server's
`WithSnapshotLimit`, past which a `cas` server sends the records alone
and the client reads them as objects.

## Exporting to ATIF

```go
docs := func(yield func(*atif.Trajectory) bool) {
    for tr, err := range export.Trajectories(sess) {
        if err != nil {
            continue
        }
        doc, err := export.ToATIF(tr, export.Options{
            Redactors: []export.Redactor{
                export.Secrets(os.Getenv("OPENAI_API_KEY")),
                export.HomePaths(home),
            },
        })
        if err != nil || !yield(doc) {
            return
        }
    }
}
err := export.WriteATIF("out/", docs)
```

`export.At(s, entryID)` builds the document of the path that ends at
one entry, which is what a consumer holding a score needs once the
outcomes a judge appended have moved the leaf; `Trajectories` is that
over each leaf. A document's steps are the context after compaction
and its `final_metrics` are the whole path, so a run that folded
reports what it spent; `total_steps` counts the path's model calls,
and a line in `notes` says so where that is not the number of steps,
and what the steps leave out. `export.WriteDocument` writes one
document under a name of the caller's, `agent/trajectory.json` for a
Harbor trial, with its media spilled beside it as `WriteATIF` does.
`export.Options.ModelName` overrides
the model name the document reports, for a consumer that derives a
provider from it, without changing the name the request was sent
with.

Each document is one root-to-leaf path with compaction applied. The
session's current path is written as `<session-id>.json`, the others
as `<session-id>_<leaf>.json`. A branch that was continued lists the
leaves it was preferred over in `extra.preferred_over`; an abandoned
one names the fork in `extra.abandoned_at`. By default the continued
branch is the one appended to last; pass `export.PreferCurrentLeaf`,
`export.PreferLabel("kept")` or `export.PreferScore` to `Trajectories`
to decide otherwise. `export.Items(doc)` reads the raw items back out, and
`export.ItemsFrom(doc)` rebuilds them, lossily, from the declared
fields of a document any producer wrote. `export.NoPassthrough()`
strips the raw items for a document a judge will read.

## Inspecting from a shell

`cmd/agentsession` reads session files without taking their lock, and
opens a store with `jsonl.WithReadOnly` or `cas.WithReadOnly`, so every
command but `repair` and `migrate` is safe to run beside a harness that is writing. Where a command
takes a file it also takes a cas store's root and a session id, and
reads the session as the file it projects to; a path inside a cas
session's directory, its one-line `header` file included, is read as
that session.

```
go install github.com/ChristopherDavenport/agentsession/cmd/agentsession@latest

agentsession show session.jsonl            # entries in file order, then the context at the leaf
agentsession show session.jsonl -leaf ID   # the context at another entry
agentsession show session.jsonl -v         # with the data of custom and extension entries
agentsession trace session.jsonl ID        # the sessions and entries that fed an entry, the leaf by default, and where the trail stops
agentsession verify session.jsonl          # rebuild every request and check its hash
agentsession export session.jsonl -out dir -secret "$OPENAI_API_KEY" -redact-home
agentsession list ~/.agent/sessions        # a jsonl store's sessions, newest first
agentsession list ~/.agent/sessions -current   # leave out sessions continued in a successor
agentsession list ~/.agent/cas             # a cas store's sessions, the same columns
agentsession show ~/.agent/cas ID          # any command, on a session a cas store holds
agentsession verify ~/.agent/cas           # the whole store, as git fsck: journal, objects, sessions
agentsession repair ~/.agent/cas ID -dry-run   # what a repair of a damaged session log would keep
agentsession repair ~/.agent/cas ID        # rewrite it from the records that read, keeping the old log
agentsession migrate ~/.agent/cas          # migrate a cas store v0.0.15 or earlier wrote
```

`trace` prints what `agentsession.Trace` finds: one line for each edge
that leads from the entry, and from what fed it in turn, to another
session or branch, indented by depth. A trail that stops says why: the
work was done in another system, the session is not held, or no entry of
it was named, among others. The walk is of the whole path, what a
compaction folded and an `omit` left out included, so it may show more
than one request held, never less. `-requests` also checks the request of
each response and of each compaction's summary on the way against its
recorded hash. `-claims NS` names a namespace whose `custom` entries hold
points a callee claimed and the writer did not verify, `-callers KIND` a
trigger's kind that says another agent sent the input: such an input is
followed to the call its trigger names, or said to name none. `-events
TYPE` names a type of event that gives another agent's words, followed
along the link to the task it names. The other
sessions
are found in the same store, or beside the file.

`verify` exits 1 on a file with a header and no entries, since nothing
was checked, and on a mismatch, a truncated final line, a run end that
disagrees with its segment, a dispatch after a reject or an answer, or a call that
ran without the dispatch the header promised. On a session a cas store
holds it also exits 1 on a `subsession` link whose session's header
names another parent or another call, which is what a line moved to a
fork after a call ID collision leaves when a level of its subsessions
was not re-derived; a file names no store to find the child in, so a
file's links go unchecked, and a child the store lacks is one that
never started. `export`
writes one ATIF document per leaf and embeds a linked subsession when
its file is beside the exported one or in the same store. `repair`
takes the session's lock and writes: it rewrites a cas session whose
log has a record that fails its checksum, as `cas.Store.Repair` does.
`migrate` opens a cas store for writing, which migrates a store v0.0.15
or earlier wrote; no read-only open reads a session of such a store
until one has, and no release before v0.0.16 reads it after. On such a
store, stop every writer, take a copy, run `migrate`, then upgrade the
readers and the writers together. A migrated store's `journal` is a
dangling symbolic link by design, which keeps a writer of v0.0.15 or
earlier from writing to it; a copy that follows links (`cp -L`, rsync
without `-l`) reports or skips it, and the next writing open puts it
back.

## Tracing

The `otel` module is the RFC's OpenTelemetry projection. `otel.Export`
replays a session's path into any tracer with the entries' own
timestamps: a session span, a span per run carrying its source and end
reason, a `chat <model>` span per model call that links the previous
turn's, and an `execute_tool <name>` span per call that links the
inference that produced it and carries each decision as an event and
the call's state when the record stopped. `otel.Wrap` decorates a
store so a live harness emits the same spans as it appends, and a
session reopened in a new process picks up the calls the last one
left pending.

```go
store := otel.Wrap(jsonlStore, otel.Tracer("my-agent"))
// ... record as usual; call store.Close(sessionID) when done ...

_, err := otel.Export(ctx, tracer, sess, sess.Leaf()) // a stored session, after the fact
```

## Packages

| package | purpose |
|---|---|
| `agentsession` | header, entries, tree, context algorithm, request hash, `Store` interface, in-memory store |
| `cas` | the content-addressed store RFC 0002 describes, laid out like a git repository: bodies and envelopes as objects under their hashes, held once however many sessions share them; a session as a ref with a header, a base, a `HEAD` and a log; a journal as the commit point, replayed on open; a head compare-and-swap; a record or mirror mark; projection to a JSONL file with the synthetic leaf marker, import held to a push's checks, push and fetch between stores, packs and a sweep that repacks as git's gc does, a sync policy, a read-only open, and a verify that walks the store as git fsck does |
| `jsonl` | the file store: one JSONL file per session with a sync policy, crash recovery and a per-session lock against a second writing process, reporting a dead holder's lock when it takes one over, or read-only and taking no lock |
| `sqlite` | a SQLite store, as a nested module so its driver stays out of the library, holding each open session against a second process, or read-only and taking no hold |
| `otel` | the OpenTelemetry projection, as a nested module: replay a session as spans, or wrap a store so a live run emits them |
| `atif` | Go types for ATIF v1.8 with unknown-member passthrough and validation |
| `export` | trajectories, ATIF conversion, redactors, writer |
| `remote` | RFC 0003 over HTTP: a server over any store (capabilities, listing, a session's state, its path, following as server-sent events, refs and their follow, shallow paths; create, leases, append, head, commit, delete, ref updates; over `cas`, the log read, durable reads and follows, objects, push, declare-record and handover) and a client that is the library's `Store`, `Writer`, `Reader`, `Follower` and `RefStore`, with an object cache, `Log`, `Path`, `FollowCommitted`, `FollowRef`, and `Push`, `Fetch` and `TakeBack` for a local `cas` store |
| `storetest` | the conformance suite every store runs |
| `cmd/agentsession` | the command: show, verify, export and list session files and the sessions of a jsonl or cas store |

## Interoperating

Three things a writer built elsewhere must agree on are written in
the RFC rather than shared as code: the request hash, the `link` entry
for subsessions, and the subsession ID, a UUIDv5 under the nil
namespace over `<parent session id>/<call_id>` that `SubsessionID`
derives. `testdata/hash/vectors.json` holds request documents
and their hashes so another implementation can test itself against the
same inputs. The Python one-liner
`json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False)`
reproduces the canonical form for requests whose numbers are integers.

## Development

```sh
make check   # gofmt, vet, deps, staticcheck, govulncheck, race tests
```

See [CONTRIBUTING.md](CONTRIBUTING.md). The format is specified in
[docs/rfcs/0001-agent-session-format.md](docs/rfcs/0001-agent-session-format.md)
and the library design in
[docs/plans/session-layer.md](docs/plans/session-layer.md).
