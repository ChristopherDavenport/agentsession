# RFC 0002: Agent Session Store

Status: draft
Author: Christopher Davenport
Depends on: RFC 0001, Agent Session Format, at draft 0.5 or later.

## Summary

A store holds sessions as content-addressed entries and mutable refs. An
**entry** is one of RFC 0001's, stored once, its body under the hash of
the body and its envelope under the hash of the envelope, immutable, and
naming its parent by hash, so that a leaf hash covers the whole path
above it. A **session** is a ref: a header, a **base** entry it
continues from or none, a **head** entry its next append will name as
parent, and a **log** of the entries it appended, in the order the store
accepted them.

A session is to its entries what a git ref is to the history it names.
Its log is its own write-ahead log, and no log, lock or recovery spans
sessions. A writer chooses how often to **commit**, making the
session's appends durable, and how much to leave as **working state**,
which a crash may take.

The JSONL file of RFC 0001 is a projection of a session: its header,
the path to its base, then its own entries in log order. A reader
verifies a projection entry by entry by recomputing hashes, and verifies
a fork against its origin by comparing one hash. Nothing that can be
checked is taken on trust.

Two writers appending to one session may both succeed. The store
assigns each entry its place in the log, and the head moves only when an
append continues it; an append that does not is a branch, recorded and
left where it was. The only write an appender can lose is the head,
and it moves by compare-and-swap.

## Motivation

RFC 0001 made the file the unit of everything: the storage unit, the
boundary within which entry IDs are unique, and the unit a header's
promises are about. That was right for a single harness writing a
single thread. It strains as soon as sessions share history.

The fork rule attempted in the format showed where. A session forked
from a point in another had to open with a copy of that point's path,
and every rule after that existed to let a reader tell copy from
original inside a file that cannot say: a rule that the copy keep the
origin's IDs, a rule that the reference carry the origin's session lest
it name the copy, a rule rewriting copied references, a rule for
members that name entries off the copied path, a rule scoping the
header's promise to the lines the writer wrote, and a rule for what a
copy may include before the promise stops being decidable. Each was
correct and each was a patch over the same missing fact.

The missing fact is identity. Git shares history for free because a
commit is named by its content, so two branches naming the same commit
share it rather than copy it. A record of agent sessions wants the same
property for the same reason, and one more of its own: a hash of the
leaf identifies the entire context that leaf was built from, which is
what a cache keyed on context needs and what a verifier of a copied
prefix needs, and both are the same operation.

The other strain is concurrency. RFC 0001 orders siblings by their
position in the file and resolves which branch is live by a marker
label, and it left open who assigns the order when two writers append
at once. A store that owns the log and the head answers both: the log
is the order, and the head is a ref, never inferred.

## Goals

- **Content-addressed.** An entry is stored once under its hash.
  Sessions sharing a prefix share its entries.
- **Verifiable.** A projection is checked hash by hash; a fork is
  checked against its origin by one hash.
- **No writer holds a lock.** Concurrent writers to one session both
  succeed; the store serialises each append only for as long as it
  takes to write its record, and the head is the only write a writer
  can lose.
- **Nothing is garbage.** Every entry a session appended stays in its
  log. Abandoned branches are the preference data a corpus is judged on,
  and RFC 0001's `outcome` entries score them.
- **Projection is lossless.** A session projects to an RFC 0001 file
  that reads back to the same entries and the same head.

## Non-goals

- A query language beyond one word match over the listing's filter
  (Search), or an index beyond what the projections and that search
  need.
- A network protocol between stores. What a store owes when it sends or
  receives a session is the exchange section's; how the bytes move is
  not this document's, and RFC 0003 defines one.
- Defining the entry's contents. RFC 0001 does; this document stores
  them.
- A spool for model output in flight; see durability and recovery.

## Terminology

The key words MUST, MUST NOT, SHOULD and MAY are to be interpreted as
in RFC 2119.

- **Entry**: as RFC 0001 defines it, addressed by its hash. The store
  holds it as an envelope naming a content object.
- **Content**: an entry's body, hashed on its own, as RFC 0001 defines;
  two entries alike in content share one content object however they
  differ in type, parent or `ts`.
- **Object**: canonical bytes addressed by their hash: an envelope, a
  content, or a media blob.
- **Context hash**: the incremental hash over the types and content
  hashes of the entries on a path whose type is `item`, `config`,
  `compaction` or `branch_summary`, as the prefix-caching section
  defines it. Record entries and responses do not enter it.
- **Session**: a ref, consisting of a header, a base, a head and a log.
- **Base**: the entry a session continues from, or none. A session with
  a base is a **fork** of the session that appended that entry.
- **Head**: the entry a session's next append names as parent, unless
  the appender names another, or the universal root (RFC 0001), the
  empty context, when the next append is a first entry. The root
  replaces what earlier drafts called no head.
- **Log**: the entries a session appended, in the order the store
  accepted them. These are the session's **own** entries.
- **Named ref**: a store-level name that points to a session, optionally
  pinned to one of its entries, moved by compare-and-swap; the refs
  section defines it. A bare "ref" in that section is a named ref. That
  a session and its head are refs is the analogy it extends.
- **Commit**: making a session's appends durable; see durability and
  recovery.
- **Working state**: a session's appends the store has accepted but not
  yet committed; a crash may take them.
- **Prefix**: the path from a session's base up to its first entry. A session's
  prefix entries are, or were, another session's own entries; a store
  may hold them without holding that session.
- **Projection**: an RFC 0001 file built from a session.

## Entries

An entry's hashes are defined by RFC 0001 in two layers: a content hash
over the body, and the entry's `id` over the envelope, which carries the
content hash. A store checks an `id` from an envelope and a content hash
without the body, and holds the two as separate objects. The `parent`
member names an entry by hash, and so do `parents`, `target`,
`first_kept`, `from`, `queued_from`, `from_link` and a `presentation`'s
`of` wherever RFC 0001
has them name an entry, and `copied_from`'s `entry`, which names an
entry of another session.

- A store computes an entry's hashes itself and MUST refuse an append
  whose `id` is present and differs from it, and MUST refuse one that an
  RFC 0001 reader would report: a body carrying a top-level member by
  one of the envelope's reserved names, a `ts` not in the one form that
  document requires, or a member that is not I-JSON. Each hashes
  consistently, so the `id` alone would not catch it, and a store
  holding one would project a line every reader must reject. A store
  MUST store an envelope under its `id` and a content under its content
  hash, and MUST NOT store two objects under one hash within a space.
  There are three hash spaces: envelopes, contents and media blobs.
  Contents and blobs are both bodies and MAY share a lookup table;
  envelopes MUST NOT share one with either; the context hash is never
  stored as an object. Storing an object whose hash is already present
  is a no-op that succeeds. `sha256:` is the only prefix, and a store
  MUST refuse an entry whose `id` carries another.
- A store MUST NOT accept an entry whose `parent` it does not hold. No
  other reference is a condition of acceptance: `parents`, `target`,
  `first_kept`, `from`, `queued_from`, `from_link`, a `presentation`'s
  `of` and `copied_from`'s
  `entry` are the writer's to place, as RFC 0001 says, and a store MAY
  report one it cannot resolve; a store does not check `copied_from`'s
  `entry`, which names an entry of another session.
- An entry is immutable. There is no update and no in-place correction;
  a correction is a new entry, as RFC 0001 already requires of entries.
- Acyclicity is structural. An entry names its parent by a hash that
  exists before the entry does, so no entry can name a descendant.

Two appends of the same type, content and `parents` under the same
parent at the same `ts` are one entry. A writer that means two entries
makes them differ; `ts` at sub-second precision is what usually does. A
log holds a hash once, so the second such append to one session is a
no-op the store reports as such.

### Content

A single hash over an entry's parent, its `ts` and its body together
would be right for the identity of a record and wrong for everything
else a hash is wanted for: the same tool output under two parents would
be two objects, and nothing could be shared or compared on its own. So
RFC 0001 hashes in two layers, as git hashes a blob apart from the
commit that names it, and a store holds the two apart.

An entry's **content** is its body, the members outside the envelope,
and its **content hash** is `sha256:` over the body's canonical bytes;
the envelope carries the type, so a body's meaning comes from the entry
that names it, as a git blob's comes from its tree entry, and a body
shared across types is one object. The `id` is the hash of the envelope
over the content hash, as RFC 0001 defines, so a file still carries the
body inline and verifies line by line, and a chain of envelopes verifies
without its bodies. Underneath, a store MUST hold content once by
content hash and MUST be able to serve an entry from its envelope and
its content. Identical bodies in a thousand sessions are one content
object with a thousand envelopes naming it.

Below the hash, an object's bytes are the store's to lay out: chunked,
compressed, packed with other objects into one file as git packs loose
objects, or deduplicated by any means, so long as the store serves
them by hash unchanged. Deduplication of large payloads is a storage
concern and not a format one, and this document does not push a
reference into the payload profile, which has no shape for one.

## Sessions

A session is created with a header and optionally a base.

- The header is RFC 0001's, and its `base` member is the base entry's
  hash or absent. `parent_session` is provenance a store does not
  validate: a fork made at an entry on another fork's prefix has a base
  in the grandparent's log, and the header may name either. A `fork_of`
  link records the session a fork was actually made from.
- A store MUST refuse to create a session whose base it does not hold or
  whose base is a `leaf` label, since the base is the first head and the
  head never rests on one, and MUST refuse one whose `media` differs
  from that of its origin, since the prefix was written in that form
  and a projection carries media in one form. The origin is the session
  it holds whose own entries include the base, found by following
  `parent_session` up from the session the header names, or, where it
  holds none, a session that holds the base on its prefix, whose
  `media` is its own origin's. An import and a receive of a fork are
  held to the same rule. A store that serves more than one principal,
  as RFC 0003's server does, looks for the origin only among the
  sessions the caller may read, asking of the sessions holding the base
  in the order above and of none after the first the caller may read:
  one it may not read is as one the store does not hold, so neither a refusal nor what the store fills in a
  fork's header from its origin (`parent_session`, `media`, `payload`)
  tells the caller anything of a session it may not read. The question
  whether the caller may read a session is the program's, and may read
  the store; a store asks it holding none of its own locks, gathering
  the sessions that hold the base first and checking what it relies on
  again once it takes them back. A session created with a base has that base as its
  head. A store MUST commit the log that holds the base, through the
  base, before it creates the fork: a fork's recovery reads only its own
  log, and a base a crash took from its origin's working state would
  leave the fork hanging from nothing.
- A session with no base starts with its head at the universal root.
  Its first append is a first entry, `parent` null.
- A session's own entry MUST name as `parent` the session's base, one of
  the session's own entries, or, in a session with no base, null.
  Branching above the base is a new session with a lower base, not an
  append to this one, so that a session's base is the one point it
  diverged from and the prefix is exactly the path to it.
- A session with no base MAY branch at the universal root: an entry
  with `parent` null is a branch at the root, as any entry is a branch
  at its parent. A session with a base has one prefix and everything it
  appends hangs from it.
- A session's header is written at creation and changes afterwards only
  in `format`. A store MUST raise the header's `format` to the minor of
  a writer that appends to the session, when that minor is later than
  the header's, durably and before the append is accepted, as RFC
  0001 requires of a writer of a file; so a reader of an earlier minor
  refuses a session a later one has continued, rather than reading
  entries it cannot represent. A raise that outlives an append a crash
  took is harmless. A store never lowers it, and a fork's header names
  a format no earlier than that of the session whose own entries
  include its base, since its prefix was written under that one.

A fork is a session created with a base. Nothing is copied: the fork's
prefix is the origin's entries, stored once. The header's `base` says
what point was diverged from, and the projection carries the path to
it, so a file built from the fork is self-contained as RFC 0001's
ingress rule requires, and a reader holding both projections checks
the fork's claim by finding the base hash in the origin's log.

A subsession that inherits its parent's context is a fork whose header
also carries `spawned_by`. A subsession that starts fresh has no base.
A retry of either is another session; a retry that inherits context has
the same base as the attempt it retries, and shares that prefix with
it at no cost.

## Append

Append is the one write that adds to a session, and it is atomic.

- An append carries the `format` its writer writes, the version of
  RFC 0001 under which it built the entry. A store MUST refuse an
  append whose `format` names a major or a 0.x minor it does not read,
  and one whose minor is earlier than the session's header names,
  since that writer could not have read the session it appends to; a
  later one raises the header, as the sessions section says. A store
  that is itself the writer, as a library's store is, carries its own
  `format` and has nothing to check but the header.
- The store MUST hold the parent, per the entry rules, and the parent
  MUST satisfy the session's parent rule above.
- The store MUST store the entry and MUST append its hash to the
  session's log at the next sequence number, unless the log already
  holds it, in which case the append is a no-op, reported as such, and
  nothing moves. Otherwise the store MUST move the head to the entry
  when the entry's parent is the head, or, for a `leaf` label, to its
  target when the head section allows and otherwise nowhere, whatever
  the label's parent; the head never rests on a `leaf` label. All three
  happen or none does.
- If the entry's parent is not the head, the head does not move, except
  for the `leaf` label the head section describes. The append succeeded
  and created a branch. The store MUST tell the appender which
  happened.
- An entry with `parent` null hangs from the universal root, and its
  append is an ordinary one: it continues when the head is the root,
  and otherwise it is a branch and the head does not move. A writer
  that wants the head on it moves it by the compare-and-swap (Head)
  once it is appended. A session with a base MUST refuse it, since
  every own entry hangs from the base.
- A store MAY hold a session for one writer at a time and refuse or
  wait for another, provided an append it accepted is never re-parented
  and the log and head rules hold. The rules above are what let a store
  accept writers concurrently, not a requirement that it do so.

Two writers appending to one session at once both succeed. If both
name the head as parent, the store serialises them: the first moves the
head, the second finds its parent is no longer the head, is recorded as
a branch, and is told so. Whether the second writer then re-appends
under the new head, sets the head to its own entry, or leaves the branch
is the writer's decision, not the store's. This is the whole of the
concurrency model, and it is the one git has for refs.

Durability is the next section's concern: an append is atomic, and a
store offers an append that returns only once committed, which RFC
0001's writing discipline requires for an entry whose type the header
names in `records`; other appends may be left as working state until a
later commit.

## Head

The head is a session's resume point, and it is a ref.

- A store MUST offer a compare-and-swap on the head: move the head from
  an expected entry to a given entry, or fail if the head is not the
  expected entry. Either may be the universal root: the head may rest
  on the root, which means the empty context, in a session with no
  base, and the next append with `parent` null then continues. The
  target MUST otherwise be the base or one of the session's own entries
  other than a `leaf` label, since the head never rests on one. A
  session with a base never rests on the root. Every store offers it, and
  offers it durable on request (Durability and recovery).
- A store that keeps sessions as RFC 0001 files, or keeps a session's
  head only in its entries, performs the move by appending a `leaf`
  label for the target, a `null` target for the root, under the
  session's lock, after the compare and
  before anything else is appended; the move is durable when the label
  is. Such a store also keeps the head where an append leaves it: after
  an append its lines would read back as having moved the head, a
  branch, since a reader of a file takes the newest line under the
  `leaf` label in force or the last line, it appends a `leaf` label for
  the head under the same lock, made durable when the entry is, so the
  head is the same after a reopen. It writes the label ahead of the
  entry, so a crash that tears the end of the write loses the entry
  and not the label, except for an entry that descends from the head,
  which only a label after it keeps from reading as the head. A store set to hold only redacted
  entries offers the move and keeps the head as every store does, since
  the label carries no content (Redacted sessions).
- Resume reads the head. There is no inference from log order and no
  marker to find. The head is what RFC 0001's leaf label was standing in
  for. The label exists only because an append-only file with a
  header that changes only in `format` has nowhere else to record a
  head move; it survives
  as the projection's marker and as a head move a file-bound writer may
  still append, and a writer built against a store uses the
  compare-and-swap instead.
- Moving the head to an earlier entry is how a session branches back.
  The next append under it is a new child, and the entries that were on
  the old head's path stay in the log as an abandoned branch.
- Appending a `label` entry whose `label` is the reserved value `leaf`
  moves the head to the label's `target` rather than to the label, once
  the entry is in the log, and does so wherever the label's own parent
  sits. A target that is not the base or one of the session's own
  entries, or that is itself a `leaf` label, moves nothing, and the
  store reports it: the label is accepted, since no reference conditions
  acceptance, and the head is held to its rule. A `leaf` label the log
  already holds is a no-op like any other re-append and moves nothing; a
  writer that wants the head moved again uses the compare-and-swap. That
  is the head move a bare file can express, where the label is honoured
  wherever it is, and a store honours it so a writer built against files
  behaves the same against a store. A store MUST refuse a `label` entry
  carrying `synthetic`, which marks a projection's own marker.

## Refs

A session's head names an entry. A store's ref names a session. A
harness names its conversations by something of its own, a channel, a
ticket or a user, and that name has to live in the store: kept beside
it, it is a map that two harnesses on one store race on. A ref is that
name, held by the store and moved by compare-and-swap, as the head is.

Two kinds of name are not refs. A session's display name, the `info`
entry's `name`, is record content: immutable, hashed, and carried by
the session. A ref is mutable store state: which session is current
for something outside the stack. It is part of no session, and a
projection to a file carries none.

- **A ref is a name and a target.** A name is one or more segments
  joined by `/`. A segment is one or more characters of `A-Z`, `a-z`,
  `0-9`, `.`, `_` and `-`, and is neither `.` nor `..`, does not end in
  `.`, and is not a Windows device name: `CON`, `PRN`, `AUX`, `NUL`,
  `COM1` to `COM9` or `LPT1` to `LPT9`, in any case and with or without
  an extension (`nul.txt`). The last two rules are for the file systems
  that drop a trailing dot or reserve those names, so that every store
  refuses what the rest do on every system. A name is at most
  200 bytes. No name is a prefix of another at a segment boundary:
  `a/b` and `a/b/c` MUST NOT both exist, as git refuses a ref under a
  ref, so a store may keep its refs as a tree. Two names MUST NOT
  differ only in ASCII case, nor may any prefix of one at a segment
  boundary differ only in case from the same-length prefix of the
  other (`A/x` and `a/y` are refused), so that a store on a
  case-folding file system behaves as every other. A store MUST refuse
  a name that breaks these rules with an error that says so, whether
  the call reads or writes.
- **A target is a session ID, and optionally an entry.** The entry,
  when present, is the one the ref pins, as a tag pins a commit: a fork
  base, an evaluation baseline. It MUST be an entry the session holds,
  its base, one of its own entries, or one on its prefix. A ref that
  pins no entry is the zero-entry form, and a reader tells the two
  forms apart by the entry being empty.
- **A store MUST offer compare-and-swap on a ref**: set it from an
  expected target to a next one, or fail and report the target it
  holds. "No ref" is a valid expected value, which is create-if-absent,
  and of two callers who create a ref at once, one MUST succeed and
  the other MUST fail reporting the winner's target. "No ref" is a
  valid next value, which deletes the ref. There is no other write to
  a ref. A store MUST decide the comparison and the write as one step
  with respect to every other update of the ref, whether made through
  the same store value, another in the same process, or another
  process on the same store. The rules about names hold across
  different refs: a store MUST NOT let two concurrent creations
  admit a ref and a ref under it.
  The compare-and-swap is by target value, as git's `update-ref` is by
  object name, so a ref moved away and back (A to B to A) is
  indistinguishable to a caller holding the old expected value: its
  update succeeds. A caller that needs more reads the ref log.
- **A ref names a session the store holds when it is set.** A store
  MUST refuse a next target whose session it does not hold with
  `no such session`, and one whose entry the session does not hold
  with `no such entry`. An update whose expected and next targets are
  equal changes nothing, and a store MUST NOT log it; it still fails if
  the held target is not the expected one. A store MUST NOT commit a
  ref update that pins an entry before that entry's append is
  committed: it commits the session first, or refuses. The append is
  the one through which the session holds the entry now: for an entry
  recovery found lost and the session appended again, the latest, not
  the first, which no longer holds it. A ref is
  durable once set, and a pin of working state would otherwise outlive
  the entry a crash takes.
- **A ref outlives its session's deletion.** Deleting a session does
  not delete its refs, and a store need not know of them. A ref whose
  session is gone is dangling: resolving it reports that the session
  is missing, and still reports the target, so that a caller can see
  which session it was and move or delete the ref by compare-and-swap.
  A ref names one incarnation of a session, not only an ID. A store MUST
  record, when it sets a ref, an identity of the target session: the
  hash of its header without `format`, which is all a writer's rewrite
  of a session changes. Resolving the ref MUST compare it with the
  session now held under that ID, and a session whose identity differs,
  one created again under the ID of a deleted session, is no session the
  ref names: the ref is dangling, as when none is held. Subsession IDs
  are derived (RFC 0001), so a deleted ID can recur. The identity is the
  store's: no target carries it, a compare-and-swap compares the session
  and entry alone, and the ref log records it with each target. A store
  MUST refuse an update whose next target is the target a dangling ref
  holds, whether its session is missing or another is now under its ID,
  with `no such session`: a ref is re-adopted by deleting it and
  setting it again, two updates, each logged, and moving a dangling ref
  to a different target is allowed. Setting a live ref to the target it
  holds changes nothing. A ref whose pinned entry the session no longer
  holds, such as one a store wrote before the rule above or one whose
  pin the medium took, dangles too: resolving it reports `no such
  entry` and still reports the target, as for a dangling session, and
  a store MUST NOT return such a target without that error.
- **Listing is by prefix, in name order.** A store MUST list refs whose
  name begins with a given string, in the byte order of the name, and
  the prefix need not end at a segment boundary. A listing that cannot
  be completed, such as one that finds a ref it cannot read, reports
  the error rather than a short list. One unreadable ref MUST NOT stop
  resolving, updating or retaining by another ref: a listing reports
  the unreadable ref by name, in its place, and goes on, a creation
  counts its name as held for the rules about names, and retention
  keeps what an unreadable ref last named, as far as anything of it
  reads.
- **The ref log records every accepted update**, in the order the
  store accepted them: the name, the old and the new target (either may
  be none), the time, and an optional reason. It is what says where a
  conversation has lived, as git's reflog does. It is per ref and
  is read newest first. A store MUST NOT accept an update it cannot
  log, and a reader that takes the store's lock for the ref MUST find
  the ref and its log agreeing: a crash between the two steps is mended
  by the store before the next update or read of that ref, whichever
  came first, in whichever order the steps ran. A store keeps a ref's
  log at least as long as the ref exists, and keeps the log of a deleted
  ref until its pruning policy removes it, as it does the trash. A ref
  created again under the name of a deleted one continues that name's
  log.
- **Refs and holds are separate.** A ref says which session is current;
  a hold or lease says who may write it. Setting a ref takes no hold on
  the session, and holding a session gives no claim on a ref. A store
  open read-only MUST refuse to move a ref, as it refuses any write, and
  MAY resolve and list.
- **Refs and continuation.** A session retired by a `continued_in` link
  is replaced by its successor, and a ref does not follow that link by
  itself: a store MUST NOT move a ref except by an update. A session
  holds at most one `continued_in` link; a writer MUST NOT continue a
  session that holds one, since a second successor would fork the
  chain. A store MUST refuse an append of a `continued_in` link naming
  another successor to a session that holds one, deciding it with the
  append, under the same lock or transaction, so that of two writers
  continuing a session at once one lands its link and the other is
  refused and discards its successor. The writer that continues a named session moves its ref by
  compare-and-swap from the old session to the new, and a crash between
  the two steps leaves the ref on the retired session. A writer
  continuing the session a ref names therefore continues the session at
  the end of its chain, and moves the ref by compare-and-swap from the
  ref's literal target, which catches a ref left behind up. A caller
  that wants the current session of a name, and not the one the ref says, follows
  `continued_in` links from the target to the end of the chain, and
  SHOULD report that it did so, which tells it the ref is behind. The
  chain walk is the caller's, not the store's, and a reader MUST stop
  at a cycle.
- **Retention keeps what a ref pins.** A store that reclaims objects no
  session holds MUST treat the entry a ref pins, and the path above it,
  as it treats a session's base: reachable. A ref that pins nothing
  keeps no object of its own, since the session it names keeps its own
  while it is held. A pin whose entry is gone is satisfied with nothing
  kept, not taken for corruption: the ref dangles, and retention does
  not stop at it.
- **Exchange moves refs** as the exchange section says.

These are store rules. RFC 0001 does not change, and a projection
carries no refs.

## Ordering

The log is the order. Each own entry has a sequence number the store
assigned as it accepted the append, and that sequence is what RFC 0001
calls entry order: it separates siblings and it says which branch this
store's log ends with. `ts` remains informational and a reader MUST NOT
order by it. Which branch is live is the head, never the order, and the
head is the fact that travels between stores; a sequence is a store's
own, as the exchange section says.

This answers the question RFC 0001 left open, who assigns the sequence
when two writers append at once: the store does, always, because it
serialises appends to a log even when it accepts them concurrently. No
session is short of an order, and no reader has to guess a head from
one.

### Following a log

A reader may tail a session's log while its holder writes, and a
reader in another process or another language will. What it may assume
of the log is this.

- **Complete records only.** A reader that tails a log MUST consume
  only whole records: in a file store, up to the last newline; in a
  store that writes a record before the objects it names are durable,
  a record whose checksum holds and whose objects it can read. An
  incomplete tail is a record being written, and the reader waits for
  it. It is not damage, and it is not an error.
- **Append-only, except named replacements.** A log only grows, with
  these exceptions, each of which changes the log's identity or
  shortens it: a holder that opens a session after a crash recovers it
  by writing the log anew; a repair or a migration writes a new log;
  a writer raising a file's header to a later format minor rewrites
  the file and renames it over; and a holder cuts back a record it
  accepted when the commit that was to make it durable failed. A reader
  tells each by the log's identity, by its size falling below where the
  reader had read, or by what the reader last consumed no longer
  standing where it was; a log that is any of these is another log, and
  the reader reads the session again rather than carry on from an
  offset. A session deleted, or created again under the same ID, is
  not a replacement of the log but another session, and a reader never
  carries on from one into the other.
- **The visible order, not the durable one.** What a tailing reader
  sees is the log's visible order: a record is visible once the holder
  has written it, which for a record whose commit is still running, or
  one a lazy commit policy has not yet committed, is before it is
  durable. A crash, or the cut after a failed commit, can take back a
  record a reader saw, and the reader finds that as a replacement above.
  A reader that must see only what is durable cannot learn it from the
  log's bytes alone, since another process cannot see an fsync, and
  reads from a store that says what it has committed, as the exchange
  section's fetch does.

The sequence in each record is the order a follower reports, in log
order, on every branch; a head is the last the log records, as for any
reader.

## Durability and recovery

A session is a ref and its entries are objects, as a git branch is a
ref over the history it names. What makes an entry part of a session is
the session's log, so what accepts and commits an append belongs to the
session alone, as a ref's update does in git: a store writes no record
wider than the session to accept an append, and replays no record wider
than the session to recover one. Objects are shared across sessions and
are written, read and swept as the entries and retention sections say.

An append is three writes — the object, the log entry, the head — and
the store promises them as one.

- A store MUST accept an append at a single point, after which it is
  visible and may be acknowledged, and before which nothing of it is
  visible. Accepting is not committing: an append may be accepted and
  committed later. An object written ahead of its append's acceptance
  is not an entry the store holds, so it cannot satisfy another append's
  parent rule.
- A store MUST offer an append that does not return until it is
  committed. A writer MUST use it for an entry the header's `records`
  names that precedes a side effect, as RFC 0001's writing discipline
  requires, and SHOULD for a `response` entry and for a
  `function_call_output` item, which is where that discipline asks for
  an fsync. A store MAY acknowledge other appends before they are
  committed, and MUST say which it did. A store MUST also offer a
  commit of a session on its own, so a writer that needs what it has
  appended durable need not append again to get it.
- A ref update that pins an entry commits that entry's append first,
  as the refs section says, so a ref never makes working state durable
  by naming it.
- A head move by compare-and-swap is accepted and committed as an
  append is, and a store MUST offer a durable one and say which it
  performed. A record mark is committed before it is acknowledged.
- After a crash a store MUST recover to a state in which every append it
  acknowledged as committed is present in full and no append is present
  in part: no log entry without its entry, no head moved to an entry the
  log lacks.
- An object whose bytes do not hash to its name is corrupt. A store
  MUST NOT serve it and MAY discard it. Content addressing is what makes
  a half-written object detectable and a rewrite of it harmless.

### Working state and commits

A session's appends accepted and not yet committed are its **working
state**. Unlike git's working tree, working state is in the log: it
moves the head as any append does, and a reader of the session sees it,
but a crash may take it. A **commit** makes a session's working state
durable, with the append or the request that asks for it: first every
object its appends name, including one already present when an append
wrote it, since another session may have written that one and not yet
committed it, and then the log through the commit. What durability
costs a store is paid per commit and not per append, so how often a
writer commits is how it trades speed for what a crash can take. RFC
0001's writing discipline names where a commit is required or
recommended; elsewhere a writer MAY leave an append uncommitted. A
commit covers one session: it does not make another session's working
state durable and does not wait for another session's commit, and a
store SHOULD NOT make one session's appends, commits or opens wait on
another's, in one process or across processes.

After a crash, a store keeps a session's working state up to the first
append whose objects the crash took or left corrupt, and drops that
append and every record the session accepted after it, head moves and
marks included, as the loss of an uncommitted tail and not as damage.
What it keeps, it commits before it accepts anything more in the
session. A writer that must know what survived reads the head.

### A log per session

The design that meets these on a filesystem is a log per session that is
the session's write-ahead log and its record. Git has no counterpart:
its ref is the record and its reflog a convenience, where here the log
is the record and the head an index of it. Each record is one line
carrying a checksum: the session's creation, naming its base; an append,
naming the entry, its sequence and where the head went; a head move; a
record mark, as the exchange section defines it; a commit, after which
recovery checks no object of an earlier record; or a loss, naming an
append recovery dropped. The objects are written first, idempotently,
since a second write of the same bytes under the same hash changes
nothing; then the records; then the head, which is an index of the head
the log's last record names and is rebuilt from it. An append is
accepted when its record is written, and a commit is an fsync of its
objects and then of the log. An fsync that fails may leave pages marked
written that never reached the disk, and a later fsync of the same file
can succeed without writing them, so after a failed fsync a store MUST
NOT count what it covered as committed until it has written those bytes
again, to a new file, or recovered the session from what the disk holds.
Since the pages a failed fsync left unwritten stay in memory, read back
as though written, recovery that keeps them writes them again too. The
reference store stops writing after any fsync of its data fails, until
it is opened again; runs one fsync of a file at a time; commits no file
another process wrote without writing its own copy; and recovers by
writing the log, and the objects of the working state it keeps, as new
files. A store appends to a session's log under the session's own lock,
as git updates a ref under its lock file and as the ordering section
requires, so appends to different sessions commit independently and at
once, and a filesystem that journals its metadata joins their fsyncs
into one of its own. The header is a file of its own, written at
creation and replaced, durably, when its `format` is raised.

A session is created by writing its header and its first records where
no session is, and making them visible under its ID in one step that
fails if the ID is held, such as renaming a directory into place; it is
deleted in one step after which nothing of it is read, such as renaming
its directory away. A session created afterwards under the same ID
starts from nothing.

A crash damages only what was written after the log's last fsync that
finished: it may cut the log short or, on a filesystem that writes a
file out of order, leave blocks unwritten anywhere after that fsync. No
fsync of the log finished after a block of it was left unwritten, so
from the first such block on nothing was committed, whatever records
follow, a commit whose fsync was in flight included, and what the crash
took there is working state, dropped as a crash's loss. Anything else
that fails its checksum ahead of such a block, a record or bytes that
are no record, is damage, reported rather than skipped, since the log is
the session's only record. The one damage the bytes cannot tell from a
crash's is a committed record the medium itself unwrote: it reads as an
uncommitted tail, and is cut as one, unless a store keeps where its
commits end. A crash leaves after such a block only the commit in
flight, at the log's end; a cut that drops a commit a later record
followed, whose fsync had finished and would have written the block,
SHOULD leave a trace: the reference store keeps the bytes it cut, and
reports them when it verifies. The head, the record mark and any other
index are rebuilt from the log and never read over it, so a crash that
leaves one behind or ahead of the log changes nothing. Recovery reads
one session's log, when the session is opened, so what a store pays to
recover a session is proportional to that session's log, however large
the store has grown. A session's log is deleted with the session and
holds nothing of any other, so there is nothing store-wide to compact.
A write a crash interrupts can leave debris no record names, such as a
temporary file not yet renamed into place; a sweep removes the debris
of a crashed write older than its grace, and a write in flight keeps
its own younger than that.

A store built on a database that has its own write-ahead log gets
atomicity and recovery from the database. Durability it must still ask
for: SQLite's WAL commit at `synchronous=NORMAL`, which the reference
store runs, is not fsynced, so its durable append is what sets the
pragma or forces the checkpoint. A store built on object storage, which
has no append, writes a session's log as objects named by the session
and a sequence, each written only if absent, so a commit is the
acknowledged write of one such object. There a writer MAY batch appends
and submit them together; until the store writes them they are not
accepted, and when it does it assigns their sequences and tells the
writer which continued the head.

What a session's log does not hold is a model call in flight. RFC 0001
forbids writing partial output as an entry, so the bytes of a response
still streaming are a harness's to buffer, outside the store, and reach
it as entries only when the items are complete. That spool is not this
document's concern, and it is not this log.

## Deletion and retention

- A store MUST NOT delete an entry that any session's log references.
- A store MUST NOT sweep an entry on any session's prefix, its base
  included: the session's projection needs it.
- Deleting a session removes its ref, its header and its log in one
  step, as the durability section says. Entries referenced by no
  remaining log and on no remaining prefix MAY then be swept.
- An object no log names may belong to an append the store has yet to
  accept. A store sets a grace period and MUST NOT sweep an object
  younger than it, as git's collector spares a young loose object for
  `gc.pruneExpire`; and when it accepts an append it MUST hold that
  append's objects, writing back any a sweep took, which is harmless
  since a write of an object is idempotent.
- A media blob a store accepted by its bytes (Media) is an object
  like any other for these rules, whatever else the store keeps: a
  store whose blobs are its only objects, such as one that keeps its
  entries in a file or a database, MUST offer a sweep that removes a
  blob no retained content names once it is older than the grace, as
  one that keeps every object does. A store sweeps when it is asked to,
  by its operator or by the program serving it: RFC 0003's server sweeps
  the store it takes uploads for (Objects), so blobs no session names
  cannot accumulate without bound where uploads arrive; a store nobody
  sweeps keeps them, as a cas store nobody sweeps keeps its objects.
  Storing a blob again restarts its grace. A sweep MUST NOT remove a
  blob that a write it raced names, an append or an import: either no
  such write lands between its reading what names the blob and its
  removing it, or a write naming a blob restarts the blob's grace
  before it lands and the sweep looks again at the blob's age, in a
  step the restart cannot interleave with, before it removes it.
- An append recovery dropped as lost, or one no commit covers whose
  objects a crash left torn, does not hold its objects for the first
  rule: nothing reads them, and a torn one is not damage for a sweep
  to stop at. A store MAY sweep them or keep them.
- A store MUST NOT sweep by reachability from heads. A session's
  abandoned branches are in its log and are its record; RFC 0001's
  `outcome` entries score them and a consumer's preference between
  branches is read from them. What a store may sweep is what nothing
  retained names, following references all the way down as git's
  collector follows a commit to its tree to its blobs: an envelope is
  retained while any log or prefix needs it; a content is retained while
  any retained envelope names it; a media blob is retained while any
  retained content names it through a `sidecar:` URL; only what is left
  may be swept, and a store may tier cold objects wherever it likes.

Nothing in a log expires, so retention is a policy over sessions and
not a sweep over entries: the log is the record, where git's reflog is
a convenience with a shelf life. A host that no longer wants a session
deletes it, and the store sweeps what nothing else needs. The lossless
form of that is to push the session to a store that keeps cold objects,
or to export its projection, and delete the ref here afterwards; a
session so archived is fetched or imported again and verifies on the
way in. Where a session is kept, the
cost of keeping it is the store's to tier, and content shared across
sessions is paid for once.

## Search

A store MAY offer search: a text query over the messages its sessions
hold. A search takes a query, the filter a listing of sessions takes,
sessions to leave out, whether to leave out redacted sessions, message
roles, a range of entry `ts`, and a limit on the hits.

- **What is searched.** In each session the filter selects, the
  `message` items among the session's own entries on the path from its
  head back to its base, or to the universal root: not its prefix, which
  is searched in the session whose own entries hold it, and not an entry
  off that path. Of those it leaves out an item marked `visible: false`,
  an item carrying `instructions_part`, which the harness composed, and
  an item carrying `copied_from`, which another session's conversation
  holds (RFC 0001, `item`), either member in any form, one the format
  does not define included, so that a search fails closed on it. So each message a session wrote is found
  once, in that session, on its own path. A redacted session is a
  session of its own (Redacted sessions), so a store holding one beside
  its original finds a message the redaction kept twice, once in each;
  a search asked to leave out redacted sessions, those whose header
  carries `redacted`, finds the original's alone. Only `item` entries are searched: not a
  `compaction`'s summary or pinned items, not a `branch_summary`, and
  not a `queued` entry, whose input is searched as the item it was
  accepted as.
- **The text of a message** is the text of each of its text parts
  (`input_text`, `output_text`, `text` and `refusal`), joined by U+000A.
- **Matching.** The reference match is agentmemory RFC 0001's (section
  3.5): the query is lowercased and split at white space into words,
  each distinct word once, and a message matches when every word occurs
  in its lowercased text as a substring of code points. Lowercased and
  white space are as that document defines them. A store MAY match
  otherwise, as a full-text index matching each word as a token prefix
  does, and says how; a caller MUST NOT assume one store's matching of
  another's. Whatever its matching, on every store a query that is
  empty, or white space alone, matches every message, so that a search
  with no words selects by its filters alone; and a store SHOULD find
  what the reference finds for a query whose words each occur in the
  messages only whole, between characters that are not letters or
  digits or at an end of the text, in any letter case, so that a query
  of whole words means the same on every store.
- **Filters.** The filter selects sessions as a listing does (RFC 0003,
  Sessions), but for its limit, which caps the number of sessions
  searched, counted after those the search leaves out by name or as
  redacted and those the caller may not read. Roles keep the messages of those roles. The
  range keeps the entries whose `ts` is after its start and before its
  end, both exclusive; `ts` filters a search and never orders it (Ordering).
- **Order.** Hits come session by session, the newest `created_at`
  first and sessions created at one instant by ID in code-point order,
  and within a session from the head back. The limit cuts that order.
- **A hit** names the session and its name, where it has one (the
  last `info` entry that set one, as a listing gives it), the entry,
  its `ts`, the message's role and a snippet: a run of the message's text around the first word of
  the query found in it, at most 200 code points in the reference.
- **Several principals.** A store that serves more than one principal,
  as RFC 0003's server does, MUST search only the sessions the caller may
  read. A session it may not read is as one the store does not hold: it
  yields no hit and counts toward no limit. The store asks the question
  as Sessions has it asked, holding none of its own locks.
- **An index.** A store that answers from an index MUST answer as the
  scan above would, but for its matching, its snippets and how far it
  lags: the same messages of the same sessions, in the same order, cut
  at the same limit, and so no hit for an entry a head move left off
  the path, or for an item the scan leaves out. The index is the
  store's, kept as it likes; this document defines none.
- **Lag.** An index MAY lag the store's writes (appends, head moves,
  and sessions created, imported or received by a push), as one
  fed by following the store's sessions does, answering as the scan
  would have over the store as it stood a moment before; a store whose
  index lags SHOULD say by how much at most, and how a caller waits for
  it to catch up. It MUST NOT lag a delete: once a delete has returned,
  no search finds anything of the session deleted. Nor does any index
  find text a session does not hold, as an index of a redacted session
  holding text of its original would.

## Media

A media blob referenced by an item is an object under its own hash. A
store holds it once however many items reference it. RFC 0001's `media`
header field fixes at creation how the session carries media: inline as
a data URL inside the item, or beside the file under a sidecar directory
named after the session, where the file name is the blob's hex digest
alone, as RFC 0001 says. An item's bytes are hashed, so a store MUST NOT
convert between the two; a projection carries media in the form the
session was written in. A sidecar blob is an object of its own and is
held once; an inline data URL is part of its entry's content and is held
once only as that content is. An item names a sidecar blob as RFC 0001
says, by a `sidecar:` URL carrying the blob's hash, so a push's closure
over media is computable: the blobs the pushed entries' items name,
each by a string whose whole value is such a URL. The text of one inside a longer
string, as a message quoting a reference holds, names no blob (RFC
0001, File): it puts no blob in a push's closure and keeps none from a
sweep.

A store that holds a sidecar session MUST accept a blob by its bytes
and store it under its hash after verifying them, so that a writer
appending a sidecar item, a redactor replacing a blob and an import can
each put the blob where the session's items find it. A store that
cannot MUST refuse to create or import a session whose `media` is
`sidecar`, rather than hold items that name blobs it can never serve.
An append naming a blob the store lacks is accepted, and the blob is
reported unresolved; a session with an unresolved blob cannot be pushed
or projected until the blob arrives.

A blob is stored with its media type: the type of the data URL it
replaced, as RFC 0001's File section restricts it, which the writer
gives the store with the bytes. The type is not part of the blob. The
blob's hash is of its bytes alone, a `sidecar:` URL names the bytes,
and no entry, context, request or blob hash covers the type, so a type
changes no hash and no reference. A store MUST keep the type it is
given and MUST return it, as given, with the bytes, as the rules below
place it. It MUST refuse a type RFC 0001 does not allow, and MAY refuse
one longer than it keeps, but MUST NOT shorten or rewrite one. A blob
given no type, or given `application/octet-stream` with no parameters,
which says no more than none, has none: a blob a store of an earlier
draft held, one imported from a 0.15 directory, one whose writer knew
no type. A reader that needs a type for a blob with none, as a writer
resolving a `sidecar:` URL to a data URL before it sends a request does
(RFC 0001, Request hash), uses `application/octet-stream`.

A type is held for a session: a session's type for a blob is what a
read of the blob for that session returns, and what the session's
projection writes beside the blob. It comes with the write that names
the blob: the type the writer stored the blob with, the type a push
carries for it, the type an import's directory gives it, and, for a
fork, as it is created and never after, the type its origin held for a
blob its prefix names. A type once
held for a session and a blob never changes, so what a reference
resolves to never changes while the session holds it; a write giving
another type, or none, succeeds and keeps it, and a session that holds
none for a blob takes the first type a write gives. Two sessions may
hold two types for the same bytes, and two items of one session whose
data URLs carried the same bytes under two types both resolve to the
type the session was given first: an item that needs its own type
keeps its media inline. A session's types go with it, deleted with the
session.

How a store holds a type before a write names the blob, and for a read
that names no session, depends on whom it serves:

- A store with one principal, a library a program uses directly, MAY
  hold one type per blob as well: the first it is given, kept once
  held, a blob held with none taking the first type given. A read for a
  session then returns the session's type where it holds one and the
  blob's otherwise, and a read for no session the blob's. A sweep that
  removes a blob removes its type, so bytes stored again after take the
  type they are then given.
- A store that serves several principals, as RFC 0003's server does,
  MUST NOT let one principal's type reach another. A type per blob
  would do both harms: a caller who uploads bytes it guesses with a
  type of its own and reads the type back learns whether another held
  them first, and a caller who uploads another's bytes first fixes the
  type the other's sessions resolve to. Such a store holds a type per
  session, as above, and per uploader for an upload no write has named
  yet, the uploader's first type kept as a session's is. A read for a
  session returns that session's type, to a caller that may read it,
  and a read for no session returns the caller's own upload's type and
  `application/octet-stream` otherwise. An upload's answer MUST NOT say
  whether the bytes, or any type for them, were held.

A push carries each blob's type with it, for every blob the closure
names, whether the receiver holds the blob already or not, so the
receiver's session holds the sender's type; a projection writes a
session's types beside its blobs as RFC 0001's File section says, and
an import takes them from the directory.

Naming an object or a blob grants nothing. A store that serves more
than one principal, as RFC 0003's server does, decides reach per
caller: a caller's write, an append, an import or a push, reaches an
object or a blob it names only if the caller itself uploaded it within
the store's upload grace (RFC 0003, Objects), or could already read a
session holding it. A write that names
one the caller cannot reach MUST be answered exactly as a write naming
one the store does not hold at all, by the same code and in the same
class of time, so the answer is no oracle of what another principal's
sessions hold, and the session the write lands in reaches nothing by
the name. Since a session holds a blob only through a write whose
caller could reach it, a session that names a blob reaches it. RFC 0003
answers such a write with `missing_object` (Writing, Import, Exchange).
A store's own caller, with no principals, reaches everything the store
holds, and these rules ask nothing of it.

## Redacted sessions

A store holds a redacted session (RFC 0001) beside its original, as a
session of its own, and treats it as any other: it is created, appended
to as its redactor redacts what the original appends, resumed by a
writer whose entries are not redacted, imported, and exchanged.
Redacting is writing sessions, and publishing is choosing which leave:
a redacted session moves to another store by push, or out by
projection, as any session does. Its closure is its entries, its prefix
and the blobs its items name, and holds nothing of its original's but
blobs the redaction kept, which are the same blobs.

- A store MAY be set to hold only redacted entries. Such a store MUST
  refuse to create, import or receive by push or fetch a session whose
  header does not carry `redacted`, and MUST refuse every entry that
  carries content, however it arrives — append, import, push or fetch,
  prefix included — and carries no `redacted`. Redaction is a property
  of what was run over an entry's content, so the check does not apply
  to the record of a head move (Head): a `leaf` label whose `target`
  names an entry of the session or the root, and which carries no
  other member at any depth, no `parents`, `legacy_id`, `normalised` or member this
  document does not define. It carries no content to have been
  redacted, and such a store accepts it, the one a head move writes
  included. A `leaf` label whose target is any other text, or that
  carries any other member, is content, and is refused without
  `redacted`. A fork of a redacted session and an entry
  a writer appended to one natively are refused alike, since neither
  was redacted. This includes a fork that holds a judge's verdict on
  the session (RFC 0001, The redacted session), which therefore stays
  in the store where it was made. It is the store a publisher pushes to, and it fails
  closed: an original, or an unredacted entry, sent to it by mistake is
  refused, not published.
- A store SHOULD answer which of the sessions it holds name a given
  ID in `redacted_from`, so that the holder of an original, who
  computes its pseudonym under the key (RFC 0001, The redacted
  session), finds what was made from it. Nothing is written into the
  original, and the store needs no key.
- A list of published redacted sessions, such as a manifest, names
  each by its own `id` and the `id` of the entry it is published at:
  its head, or an earlier entry when the publisher publishes it up to
  one, such as the entry a verdict judged. It MAY carry each session's
  `redacted_from` as the header holds it. It MUST NOT carry an entry
  hash of an original, nor a session ID that is not in the format's ID
  space (RFC 0001, The redacted session). The mapping from a redacted
  session to its original stays with the holder of the original and
  its key.
- Deleting an original deletes nothing a redacted session made from it
  holds: a blob both name stays while the redacted session names it, as
  deletion and retention says.

## Projection to JSONL

`ToJSONL(session)` builds an RFC 0001 file:

1. The header, with `base` set when the session has one.
2. The prefix, first entry first: the path from its first entry to the base, every
   entry on it, each as its canonical line with `id` set to its hash.
3. The session's own entries in log order, the same way.
4. If RFC 0001's resume rule over the lines already written would not
   name the head, a `label` entry whose `label` is the reserved value
   `leaf`, naming the head, carrying `synthetic: true` and the head
   entry's own `ts`, so that one store projects one session to the same
   bytes every time and two stores whose logs agree do too, appended as
   a child of the last line written, so that the rule lands a reader on
   the head. A genuine `leaf` label among the own entries stays in force
   in the file, which is why the test is the rule and not the last line.
   This entry is the projection's, not the session's: it is not in the
   log, the member says so, and reading the file back does not make it
   an entry.
5. A session whose `media` is `sidecar` projects its blobs beside the
   file, each named by its hex digest as RFC 0001 says, with its media
   type beside it in `<hex>.type` when it has one, since RFC 0001
   counts a sidecar as part of the session and the file is not
   self-contained without it.

The prefix is what keeps the file self-contained: the material the
model was sent is in the file, and the header says where it came from.
It is the same duplication RFC 0001 accepts for compaction and the same
trade, a file that answers what the model was sent without resolving
anything, and a store pays it only on export.

Reading a projection back yields the same entries, since the hashes are
in the file and a reader verifies each, and the same head, from the last
own entry or the marker. A store imports a projection as follows: each
line but a synthetic marker is an entry it stores under its hash, the
prefix entries join no log, the own entries join the imported session's
log in file order, and the head is what RFC 0001's resume rule gives,
held to the head rule: when the rule names a prefix entry the head is
the base, when it names a `leaf` label the head is the nearest ancestor
that is not one, the base when no such ancestor lies above the base, and
the root in a baseless session with none, and the store reports any of
these. An import is held to the checks a push is: the own entries hang
from the base or from each other, or from null in a baseless session,
and `media` equals that of a held session whose own entries include the
base. The marker names the head and is then discarded, so an export and
import cycle adds nothing, and a genuine `leaf` label a writer appended
is an entry like any other. A store that keeps a session's head only in
its entries cannot hold a head the marker names, since keeping it would
add an entry the session never had, and MUST refuse a file carrying one
rather than lose the head. Two refusals follow. The imported session
keeps the header's `id`, and a store already holding a session with that
ID MUST refuse the import. It keeps the header's `format` too: a store
MUST create an imported session with the `format` its file declares,
and raise it only as Sessions requires of an append, since a reader
migrates a file in memory and never rewrites it (RFC 0001, Versioning),
and a session nothing has continued holds only entries written under
the minor its file names. A file earlier than 0.5, whose entries a
reader rewrites as a 0.5 file's (RFC 0001, Versioning), is imported as
that migrated file, with `format` `agentsession/0.5`, since the entries
the store holds are those and not the file's.
Earlier drafts said nothing of the format, and the reference stores
created an imported session at the format they write. An import is
committed before it is acknowledged. An importer MUST verify each line's hash and
MUST refuse a file in which one fails. A file whose header carries
`redacted` is imported as any other is: a redacted session is a session
of its own, under an ID of its own, and RFC 0001 requires its lines to
verify against themselves. An
importer MUST refuse a header carrying `redacted_from` without
`redacted`, which RFC 0001 calls malformed.

An import of a session whose `media` is `sidecar` takes the session's
directory with the file, as projection writes it beside the file. It
verifies each blob the items name against its name, refuses the import
when one fails, as it does a line that fails its hash, and stores each
as an object, with the type the directory gives it (Media); a type file
that holds no media type refuses the import too. A blob an item names that the directory lacks and the
store does not hold is reported unresolved, as an append reports one,
and the session cannot be pushed or projected until the blob arrives. Earlier drafts refused every
redacted file, from when redaction left a file that did not verify.

## Exchange between stores

A session moves between stores as a push or a fetch. The wire protocol
is a non-goal; what a store owes when it sends or receives one is not.
Exchange is between stores and is not import: import is of a projection
file, and its refusal of a session the store already holds does not
apply here, where holding the session already is the usual case.

- **A push carries the closure of the session**: its own entries and
  their contents, its prefix entries and their contents, and its media
  blobs, each with its type (Media). The prefix goes because the receiver's parent rule needs it,
  and the receiver retains it under the prefix rule even when it never
  holds the origin session. A push carries the sender's record mark for
  the session, and until heads are signed, which a later document takes
  up, the receiver takes the sender's word for it: the rules here are
  what two honest stores agree to, not a defence against a dishonest
  one. A sender MAY negotiate what the receiver lacks. A receiver admits
  objects as it admits an append, hash verified and parent first, with
  one difference: admission under exchange moves no head. Exchange never
  rests on working state: a sender MUST commit the session before it
  pushes or serves it, and one that cannot, such as a store open
  read-only beside another process's writer, MUST serve only what that
  writer's log shows committed, which may include an append whose
  commit is still in flight and that the writer takes back if the
  commit fails; a receiver MUST commit what it admits, and a mark it
  sets, before it acknowledges them. A `leaf` label
  among the pushed entries is an entry like any other here, and the head
  moves only by the compare-and-swap below.
- **A receiver that lacks the session** first admits the prefix, so that
  it holds the base, then creates the session from the pushed header
  with the pushed base as its head, or the root when there is no base,
  and then admits the own entries. A receiver that holds a session with
  that ID MUST refuse the push unless the pushed header equals the held
  one apart from `format`, since a header is fixed at creation but for
  its `format`, and two sessions alike only in ID are not one session;
  their union would be no session at all. The receiver keeps the later
  of the two formats, as the sessions section requires of an append, and
  refuses a push whose header names a minor it does not read.
- **The log merges as a set.** The receiver takes the union of the two
  logs and assigns its own sequence in the order it admits entries,
  admitting a parent before its child so that the merged log projects as
  a valid file, and MUST refuse a push whose own entries do not each
  name as `parent` the base, another own entry of the union, or, in a
  session with no base, null. It MUST also refuse an exchange that
  would admit a function call whose `call_id` a function call it holds,
  and the sender does not, already carries: RFC 0001 makes a `call_id`
  unique in a session, and two stores each appending a branch cannot
  see the other's calls, so only the merge finds the collision. A
  repeat the sender already holds, as a session written before that
  rule may, is carried as it is. The refusal holds for every later
  exchange of the session between the two stores, since each still
  carries the other's call; as with two records below, one store
  pushes its line as a session with a base and deletes its copy. The
  line takes the subsessions its calls and its host's links spawned
  with it, each under an ID derived from the new session's as RFC 0001
  derives a subsession's, over `["spawn",…]` for a child the host
  started, and their own subsessions from theirs, recursively. A
  `spawn_id` that a `subsession` link the receiver holds, and the
  sender does not, already carries is refused as a `call_id` is.
  Every `subsession` link in the line and in the moved subsessions
  names the new ID, which changes the ids of the entries from that
  link on. Under the old IDs the subsessions would stay those of the
  session the line left, and the one for the repeated `call_id` would
  have the ID of the subsession the other store spawned for its own
  call. A link left naming an old ID names a session whose header
  gives another `parent_session`, which a verifier that reads link
  targets reports, as RFC 0001's `link` section says. Two stores may hold one session with different log orders
  and both are correct: the order says which branch was written last
  in that store, and the head is the fact that travels. Sequence
  numbers are never synchronised.
- **The entries land whether or not the head moves.** A push is two
  steps, admission and then the head, and only the second can fail.
  The head moves by compare-and-swap, with the expected value the
  remote head the sender last saw, or the head a freshly created
  session has when the receiver lacked it. A push whose expected value
  is wrong leaves its entries in the log as a branch and reports that
  the head did not move, which is what an append that is not a
  fast-forward does. A force is an explicit override, and a store MUST
  distinguish it from a push that fast-forwarded. With the record mark
  below, a wrong expected value means two stores each believed they
  were the record: a mirror declared itself the record while the old
  one continued, or a handover was retried across a failure. The
  compare-and-swap is what reveals it. There is no merge of heads: the
  two lines are a fork, which the format represents, and the loser's
  answer is to push its line as a session with a base rather than to
  reconcile.
- **One store of record, enforced between stores that exchange.** A
  store marks each session it holds as one it is the record for or a
  mirror of, and the reference schema carries the mark. The mark is set
  at birth: a session created locally is the record here; a session
  imported from a projection is a mirror unless the importer declares it
  the record, since a file cannot say whether the store that wrote it
  still holds the session and two records would otherwise surface only
  at the next push; a session created by a push or a fetch is a mirror
  unless the push is a handover. A store that is a mirror MUST refuse a
  local append and a local head move for that session, accepting both
  only through exchange, so a mirror's head follows the record's because
  nothing else can move it. A push from a store that is not the record
  MUST be refused. A handover is a push that sets the mark at the
  receiver and then clears it at the sender, each atomically with its
  own step and in that order, the sender clearing only once the
  receiver has acknowledged its mark committed, so that a failure
  between the two leaves two records and never none; two records are
  what the compare-and-swap above reveals, and the sender finishes the
  handover by clearing. A
  mirror whose record has deleted the session without handing it over
  may declare itself the record, since nothing else can advance it.

- **A push can carry refs.** The sender names the refs it pushes with
  the session, each as a name and the target it expects the receiver
  to hold, and the receiver moves each by compare-and-swap once the
  closure is admitted and the head step is done, to the pushed session
  and entry, with the same two steps and the same failure as the head:
  the entries land whether or not a ref moves, and a ref whose expected
  target is not the held one is refused, reported by name with the
  target the receiver holds, and left where it was. A refused ref does
  not undo the closure and does not stop the other refs. A ref whose
  name breaks the rules above is refused the same way. Refs never merge,
  and a fetch carries the refs the fetcher names in the reverse way:
  two stores that disagree on a ref disagree until one of them moves
  it. A ref is not mirrored by being a mirror: the record mark governs
  a session's writes and not a ref's, and a receiver that is a mirror
  of the session still moves a ref to it, since a ref is the receiver's
  own state.

Fetch is the reverse, and any store may fetch from any store that holds
the session, a mirror included, since a mirror holds what the record
pushed it. The two rules turn on who initiates and not on which way the
bytes move: a push is initiated by the sender and only the record may
initiate one; a fetch is initiated by the receiver and any holder may
serve it, the record mark travelling with the session either way. A
fetch admits entries as a push does and moves the fetcher's head to the
fetched head only when the fetcher is a mirror and the fetched head
descends from the fetcher's or the fetcher has none, so a fetch from a
stale mirror moves nothing and says so; a record's head moves only by
its own writers. Publishing a corpus is pushing a manifest, which a
later document defines, and the objects it closes over. Archiving a
session is a handover to a store that keeps cold objects followed by
deleting the ref here, and taking it back is a handover the other way; a
fetch alone yields a mirror, which is what a reader wants and a writer
does not.

## Verification

A reader of a projection computes every entry's content hash and then
its envelope hash, compares the latter to its `id`, and reports a line
that fails, as RFC 0001 requires of every reader; a projection is a file
like any other.

A reader holding a fork's projection and its origin's checks the fork
with one comparison: the fork header's `base` is one of the origin's own
entries or on its prefix. Because the hash covers the whole path,
agreement on that hash is agreement on every byte of the prefix. RFC
0001's conformance suite asks for a forked fixture whose base is found
in its origin; this is that check, and it is one lookup.

A store's own verification, as git's fsck, covers its refs and their
logs as well as its sessions: it reads every ref and every record of
every ref log, and names a ref whose target or log does not read. A
store offers a repair that restarts a damaged ref log from the ref's
current target, the target the ref held until the damage: the new log
begins with one record that sets the ref to that target and says it
was recovered, and the damaged log is kept, and reported, until an
operator removes it, since it is the ref's only history. The current
target is the one resolving the ref reads, never the stored value
alone: where the stored value lags the log, because the log's last
record moves the ref from that value to another (an update, a creation
among them, recorded and not yet made), the record's target is the
current one, and the repair makes the stored value hold it. A repair
MUST NOT move, revert or delete a ref that a resolve before it would
have read whole; where the stored value does not read, the last record
that does names the target.

`request_hash` is unchanged; RFC 0001 says how the two hashes divide
the work.

## Prefix caching

An entry hash is the wrong key for a provider's cached prefix. It
covers `ts`, so two sessions that sent the same system prompt and the
same first message a second apart have different hashes where the
provider has one prefix, and it covers record entries, so a `dispatch`
on the path changes the hash and not the request.

The **context hash** is the key a store can compute as it appends. It
is defined over the path ending at an entry, by the entry's type and
not by any later leaf:

- An entry **contributes** when its type is `item`, `config`,
  `compaction` or `branch_summary`. A `response`, a record entry and an
  extension entry do not.
- The context hash before any contributing entry is `sha256:` over the
  canonical bytes of the JSON value `null`: the universal root's. A
  first entry that does not contribute has that value.
- At an entry that does not contribute, the context hash is its
  parent's, unchanged.
- At an entry that contributes, the context hash is `sha256:` over the
  canonical bytes of a three-element JSON array: the parent's context
  hash, this entry's `type`, then this entry's content hash, the hashes
  as strings carrying their `sha256:` prefix. The type is there for the
  reason a git tree entry records a mode beside its blob hash: an `item`
  and a `config` with identical bodies are different context. For a
  `compaction` the content hash used here is over the content with
  `first_kept` replaced by a two-element array of the context hash at
  the entry it names and that entry's `type`, when the entry is on the
  path ending here, and by `null` otherwise — the type because a record
  entry and its contributing parent share a context hash while a
  compaction keeping from one keeps a different item list from one
  keeping from the other; for a `branch_summary` it is over the content
  with `from` removed, present or not, since the leaf that was left is
  provenance and not context, and a store need not hold it; and for an
  `item` it is over the content with `queued_from` removed, and
  `from_link` and `copied_from` where RFC 0001 defines them, for the
  same reason. On an
  `item` holding a `function_call_output`, `failed` is removed where RFC
  0001 defines it, `true`: it is a record member that reaches no
  request, so two sessions whose model saw the same output share a key
  whether or not their harnesses marked the call failed. `trust` is
  removed from an `item`, a `compaction` and a `branch_summary` where
  RFC 0001 defines it, since 0.15, and `instructions_part` from an
  `item`, in either of its forms since 0.18, and `trust` from each instructions part of a `config` and of
  a `compaction`'s checkpoint, where RFC 0001 defines them, since 0.17,
  and `requested` and `instructions` from a `compaction` where RFC 0001
  defines them, since 0.21, and `request` from a `compaction` and a
  `branch_summary`, since 0.28, for the same reason. For every type, `legacy_id`, `normalised`, `redacted`, and on an `item`
  `response` and `source` are removed as well, since each is provenance
  a provider or a harness minted per run and none reaches the model;
  `response` above all, which a provider mints anew for every call, so
  two sessions replaying one conversation would otherwise never share a
  key past the first model output, so a migrated body and the same body
  written natively give one key while their content hashes differ. The
  key then depends on context and not on the identity of the entries
  that shaped it, and two stores compute it from the path alone.

It excludes `ts` and `parents`, it is incremental, and two sessions
whose context entries are byte-identical share it, a compaction
included. Sibling forks share it up to the fork by construction. Two
limits are worth knowing. Content covers every member of an entry,
undefined ones included, so a harness member on an `item` that never
reaches the model still moves the key; a harness that wants the key
stable keeps such detail in a record entry, as the writing discipline
already asks of per-run content. And an extension entry that its
extension puts in context is excluded, since a store cannot know the
extension, so two paths that differ only in such an entry share a key
while their requests differ; `request_hash` tells them apart.

It is a hash over history, and `request_hash` is a hash over what was
sent. On a path with no compaction the two identify the same request.
After a fold they part, since the context hash still covers the entries
the fold excluded and `request_hash` covers the summary that replaced
them; a router that wants a key past a fold computes `request_hash` from
the path as a reader would. Keying a router on either is a routing
decision, and RFC 0001's request hash section is about what neither can
promise: equal hashes say the same entries were sent, and say the model
saw the same leading tokens only where the provider's template,
tool-schema serialisation and tokenizer are deterministic. The
writing-discipline rule that keeps per-run content out of the request is
what keeps the key stable at all.

## Reference implementation

The SQLite store of the reference library becomes the following, from a
layout keyed on a session and a sequence today, and another store is
conforming if it satisfies the rules above by any layout.

```sql
CREATE TABLE contents (hash TEXT PRIMARY KEY, bytes BLOB NOT NULL,
                       media_type TEXT NOT NULL DEFAULT '');
CREATE TABLE entries  (hash TEXT PRIMARY KEY, type TEXT NOT NULL,
                       parent TEXT, ts TEXT NOT NULL, parents TEXT,
                       content TEXT NOT NULL, context TEXT NOT NULL);
CREATE TABLE sessions (id TEXT PRIMARY KEY, header TEXT NOT NULL,
                       base TEXT, head TEXT,
                       record INTEGER NOT NULL);
CREATE TABLE log      (session TEXT NOT NULL, seq INTEGER NOT NULL,
                       hash TEXT NOT NULL, PRIMARY KEY (session, seq),
                       UNIQUE (session, hash));
CREATE TABLE edges    (parent TEXT NOT NULL, child TEXT NOT NULL,
                       PRIMARY KEY (parent, child));
CREATE TABLE session_media (session TEXT NOT NULL, hash TEXT NOT NULL,
                       media_type TEXT NOT NULL,
                       PRIMARY KEY (session, hash));
```

`contents` holds each body once, media blobs included, and a row leaves
it only when no retained `entries` row's `content` and no retained
content's `sidecar:` URL names it, an `entries` row being retained while
any log or prefix needs it; a blob's `media_type` is the type a store
with one principal may hold for it, outside the bytes its hash covers,
and `session_media` holds each session's type for a blob, its rows
leaving with the session; `entries` is the envelope, naming its
content and carrying the context hash the store computed at append;
`record` is the mark the exchange section enforces, set when this store
may advance the session. The sketch declares no foreign keys. The rows
are immutable and content-addressed, so a constraint buys little and
costs a lookup on every append; the append's own rules are what keep the
tables in step.

`edges` is the reverse index the parent hashes cannot give: finding an
entry's children, a session's leaves and the subtree below a point all
walk it downward. It spans sessions, since an entry's children may be in
several logs, so a session's leaves are the entries of its log with no
child in that same log. A store at scale keys objects by hash, which
spreads writes rather than hot-spotting a tail, keeps a membership table
per session rather than a session column on the entry, since an entry
belongs to every session whose prefix it is on, and avoids a secondary
index ordered by time, which puts the tail of every busy session on one
range again.

## Relationship to RFC 0001

RFC 0001 defines what an entry is, what a file is, and how a reader
rebuilds a request from a path. This document defines where entries live
and what a session is. The dependency is one way: a conforming RFC 0001
file can be read without any store, and a store's projection is such a
file. What this document takes off RFC 0001 is everything a file was
doing that a ref does better: the durable leaf marker as a resume
mechanism, the ordering open question, and the fork rule that would
otherwise have had to make a copy testify to being one.

## Open questions

- What a store owes an importer of a projection whose prefix it already
  holds under a different session: nothing but the log entries, since
  the entries are the same entries. Whether it should record that the
  two sessions share a base is a query the `edges` table answers.
- Retention of swept objects: whether a store MUST keep a tombstone so a
  reference to a deleted session's own entry can be told from a
  reference to an entry that never existed.
- Shallow boundaries. A push carries the full prefix and a store holds
  an entry's parent before the entry, so a long session that compacted
  early pushes its pre-compaction history to every mirror forever. The
  envelope layer makes a chain verifiable without its bodies, so a store
  could hold envelopes above a compaction and no contents, as git holds
  a graft. Not needed yet.
- A base whose prefix converges an entry off the prefix. An entry on the
  path to the base may name in `parents`, with no `session`, an entry of
  the origin that is not on that path, such as a branch it merged. The
  fork's projection opens with the prefix alone, so it names an entry
  its file does not hold, and RFC 0001's reader refuses the file. The
  reference implementation refuses such a base at creation, in every
  store, so that nothing is written a reader cannot read. The
  alternatives are a reader rule that a prefix entry's `parents`
  resolves in the origin named by `parent_session`, or a projection that
  carries the merged entries beside the prefix; either changes what a
  fork's file holds, and neither is taken until a harness needs to fork
  below a merge.
