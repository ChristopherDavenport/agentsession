# Changelog

All user-visible changes to this library. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
uses [Semantic Versioning](https://semver.org/); before v1.0.0 minor
versions may break the API.

## v0.0.50 - 2026-12-28

- **Breaking.** The module requires Go 1.26 (was 1.25), as openresponses
  does from v0.0.28. A module that requires this one has to declare Go 1.26
  too.
- Dependencies: openresponses v0.0.28, up from v0.0.23.

## v0.0.49 - 2026-12-27

- **Breaking (format): Format 0.28 (RFC 0001, draft 0.28).** `Format`
  and `FormatMinor` name 0.28, so a writer raises every file it appends
  to and a reader of 0.27 refuses it; a 0.5 to 0.27 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header.
- **Added: the request of a summary (RFC 0001, Request of a summary,
  since 0.28).** `CompactionEntry.Request`, a `SummaryRequest`, holds
  what the path does not of the request that wrote the summary:
  `Config`, its settings, whose `Omit` says what was left out or sent as
  a placeholder, `Items`, the prompt added, and `RequestHash`.
  `RequestContext`, `PresentedFor` and `Verify` take a compaction's ID,
  and `Verify` tells a request that matches, one that does not
  (`ErrHashMismatch`) and one there is nothing to check of (`ErrNoHash`)
  apart. `SummaryHashFor` computes the hash for a writer to compare with
  the request it sent, and for a redactor: a `Rewriter` removes the
  original's. `Trace` has a step for each compaction (`TraceCompaction`),
  and `agentsession verify` and `trace -requests` check a compaction's
  request beside the responses'.
- **Changed: an item's `from_link` may name a `subsession` link (RFC
  0001, item, since 0.28).** It named a `peer` alone; now it names any
  callee's link before it on its path, never a cancel notice, so a writer
  ties what an agent says while it works, and what a later call reads of
  that work, to the link of that agent.
  `VerifyRecords` applies the wider rule to a file of any minor, and
  `ErrBadFromLink` says "callee's link". A reader of 0.27 reports such an
  item, and refuses a 0.28 file by its header in any case.
- **Added: `Trace`, the walk back from an entry.** `Trace(s, entry,
  resolve, words)` lists every other session and point that fed an
  entry (`TraceStep`), depth first, along `parents`, `subsession`, `peer`
  and `judged_by` links, `copied_from`, a branch summary's `from` and the
  header's `base` and `parent_session`, with the edge that led there.
  Where the trail stops the step's `Err` says why: `ErrChildElsewhere`,
  `ErrNoSession`, `ErrNoPoint`, `ErrNoEntry`, `ErrNotTaken`,
  `ErrNoCallee`, `ErrNoCaller` or `ErrClaimed`. A link carrying a `url`
  is never resolved to a session held here, but where the host started the
  callee and serves it itself, which that session's own input says. An
  output that holds none of the callee's words, as the line that its work has
  begun, is a step to the session with no point and no `Err`. `TraceWords` names what
  the format leaves to the writer: the namespaces of the `custom` entries
  that hold points a callee claimed, in the `origins` of their data
  (`Claims`), and the trigger kinds that say another agent sent an input
  (`Callers`).
- **Added: `agentsession trace <session> [entry]`** prints it, and with
  `-requests` checks the requests on the way against their hashes.
- **Changed: a child the host started is counted past its first answer (RFC
  0001, link, Cost across sessions, since 0.27).** `DelegatedWork`
  counts it over the union of its paths to every entry a `parents` after
  its link names and to its resume leaf, where it counted the path to the
  first entry named alone. `Delegated.Leaves` holds each of them, the
  resume leaf with `Named` false unless a `parents` names it, so a reader
  that says a leaf was taken for want of one named says it of such a
  child only when that leaf is alone, as the ATIF export does. Every
  call counted before still is, a child with nothing named is unchanged, and a call's own child is
  counted as before. The cost of a path with such an entry named now
  grows as the child works on. No file changes.
- **Changed: the ATIF export embeds a host-started child at the path
  that holds the most of the entries its cost counts (RFC 0001,
  Projections/ATIF, since 0.27).** It embedded the path to the first
  entry a `parents` names, so the document showed less than the cost
  counted. The entries on other branches are listed in the reference's
  `extra` as `child_leaves_left_out`, and the notes say so. The
  reference's `child_leaf` is then most often the resume leaf, with
  `child_leaf_named` false unless a `parents` names it.
- **Changed: a link with a `url` is never resolved to a session held
  here.** The `session` beside a `url` is another system's word.
  `DelegatedWork` looked it up and counted a session of that ID; it now
  always reports the callee as `ErrChildElsewhere`. The ATIF export
  embedded one for a spawn link with a `url`, and no longer does.

## v0.0.48 - 2026-12-18

- **Breaking (format): Format 0.27 (RFC 0001, draft 0.27).** `Format`
  and `FormatMinor` name 0.27, so a writer raises every file it appends
  to and a reader of 0.26 refuses it; a 0.5 to 0.26 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header.
- **Added: `is_error` on a function call output (RFC 0001, item, since
  0.27).** The member `openresponses-experimental.is_error`
  (`MemberIsError`), the boolean `true`, says the output is an error
  result, as MCP's `isError` does; it is not a status and may
  accompany `late.status: completed`. `IsErrorOf` reads it (false for
  absent, `false`, or another form) and `MarkError` writes it, in
  either order with `MarkInterim` and `MarkLate`. An append refuses a
  value that is no boolean or the member on an item that is no output
  (`ErrBadIsError`) and `VerifyRecords` reports the same. The otel
  module sets a call span's error status for such an output, as it
  does for an entry that failed. ATIF export keeps it in the step's
  raw item, ATIF having no flag for it.

## v0.0.47 - 2026-12-17

- **Breaking (format): Format 0.26 (RFC 0001, draft 0.26).** `Format`
  and `FormatMinor` name 0.26, so a writer raises every file it appends
  to and a reader of 0.25 refuses it; a 0.5 to 0.25 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header.
- **Added: `interim` and `late` on a function call output (RFC 0001,
  item, since 0.26).** They are members of the item, the payload
  profile's shared extension members `openresponses-experimental.interim`
  and `.late` (`MemberInterim`, `MemberLate`), in the request the path
  builds and under every hash the item is. `InterimOf` and `LateOf` read
  them, tolerant of a malformed value; `MarkInterim` and `MarkLate` write
  them; `Interim`, `Late` and the statuses `LateCompleted`, `LateFailed`
  and `LateCancelled` are their types. A late output is an ordinary item
  on the path under the call's `callee` trigger. It never changes the
  state of its call: one for a call with an output is an input, one for
  a call with none answers it. An append refuses a member where the
  format does not define it (`ErrBadLate`) and a second late output for
  a call on a path (`ErrLateRepeated`); `VerifyRecords` reports both and
  a late output naming no function call before it (`ErrBadLateCall`).
- **Added: the `presentation` record entry (RFC 0001, presentation,
  since 0.26).** `PresentationEntry` (`TypePresentation`, `Of`,
  `Items`, `By`; `NewPresentation`, `NewPresentationWithdrawn`) says
  what an adapter sent to the model in place of entries on the path.
  An absent `items` withdraws (`Withdraws`), an empty one sends nothing.
  It contributes nothing to the context, so the request and every
  `request_hash` are the ones the path gives. An append refuses a
  presentation with no `by`, no entry, an entry twice or an entry that
  is no item entry before it (`ErrBadPresentation`), and
  `VerifyRecords` reports the same. A redactor leaves a presentation out
  with any entry it names (`RemapRefs` refuses it with `ErrNoPlace`) and
  keeps `by` as written.
- **Added: `Presented`, `Session.PresentedAt`, `Session.PresentedFor`,
  `PresentationsInForce`, `PresentationFor`.** `Presented` gives what
  was sent: the context with the presentations in force applied, the
  items at the place of the last entry each names, then the omit
  setting. It is not hashed and nothing verifies against it.
  `PresentedFor` does it for a response's request with the
  presentations before the response. A presentation is in force until
  a later one names any entry it names, which replaces it whole.
- **Changed: the ATIF export.** A presentation rides on the next step
  and the step of an entry it names carries it as `presented_by`; a
  late output is a step of its own at its place, labelled `late_call_id`,
  instead of an observation of its call's step. A call id repeated in an
  old file no longer turns the second call's output into an orphan.

## v0.0.46 - 2026-12-15

- **Breaking (format): Format 0.25 (RFC 0001, draft 0.25) (#319).** `Format`
  and `FormatMinor` name 0.25, so a writer raises every file it appends
  to and a reader of 0.24 refuses it; a 0.5 to 0.24 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header.
- **Added: `place` on an env entry (RFC 0001, env, since 0.25) (#319).**
  `EnvEntry.Place` holds the place statement of the file system `cwd`
  is a path in, beside `workspace`, as agentworkspace RFC 0001 defines
  it: a JSON object carried as written and not read into.
  `EnvEntry.SetPlace` sets it and refuses a value that is not a JSON
  object (`ErrPlaceForm`), which an append also refuses for a place held
  as written. It is never compared for a substitution: `SameWorkspace`
  and `Substitutions` read `workspace` alone. The ATIF export carries it
  beside `workspace`, and a redactor removes it whole, with the
  `normalised` records under it: a store that holds only redacted entries
  refuses an env entry that holds one or such a record (RFC 0001, Every
  redacted entry).
- **Changed: clearing an env entry's unknown members no longer removes
  `place` (#319).** `place` is a typed member, so a redactor that clears an env
  entry's unknown members to drop what it does not know must clear
  `EnvEntry.Place` as well.

## v0.0.45 - 2026-12-10

- **Breaking (format): Format 0.24 (RFC 0001, draft 0.24).** `Format`
  and `FormatMinor` name 0.24, so a writer raises every file it appends
  to and a reader of 0.23 refuses it; a 0.5 to 0.23 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header.
- **Changed: delegated work is counted each entry once across the
  sessions counted (RFC 0001, link, Cost across sessions, since
  0.24).** `DelegatedWork` leaves out of a child's `Calls` every model
  call the path holds or a session returned before the child holds, so
  a child with a base, a fork of its parent's conversation, is counted
  for what it wrote and not for the prefix it inherited, which was
  counted once more in every such child. A child with no base is
  counted as before. The ATIF export's cost follows.
- **Added: `SubsessionAttemptID`**, the session ID the format
  recommends for the n-th attempt after the first of a call,
  `<parent>/<call_id>/<n>`, and `SubsessionID` of the call for the
  first. The RFC's `link` says each attempt has a subsession link of
  its own carrying the call's `call_id`; storetest's `SubsessionFork`
  creates two attempts of one call as sessions with a base and
  `spawned_by` and verifies their links, in every store.

## v0.0.44 - 2026-12-07

- **Breaking (format): Format 0.23 (RFC 0001, draft 0.23).** `Format`
  and `FormatMinor` name 0.23, so a writer raises every file it appends
  to and a reader of 0.22 refuses it; a 0.5 to 0.22 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header.
- **The trigger kind `callee` (RFC 0001, queued, since 0.23).**
  `TriggerCallee` marks an input carrying the late result of the call
  its `ref` names by `call_id`, such as a task's result; its `task`
  member is the callee's ID for the work. `NewCalleeTrigger` builds one
  and `Trigger.CalleeTask` reads the task back. `VerifyRecords` reports
  `ErrBadCalleeRef` for a callee trigger (an item's `source`, a queued
  entry's or a run start's `trigger`) whose ref names no function call
  before it on the path. A rewrite keeps the kind as written and its
  ref with the call IDs. `WordsOf` reads a message carrying it as
  composed, as for any kind but `human`.

## v0.0.43 - 2026-12-05

- Dependencies: every module requires openresponses v0.0.22, up from
  v0.0.20; `otel` and `sqlite` require agentsession v0.0.42, the
  latest.

## v0.0.42 - 2026-11-26

- **Breaking (format): Format 0.22 (RFC 0001, draft 0.22).** `Format`
  and `FormatMinor` name 0.22, so a writer raises every file it appends
  to and a reader of 0.21 refuses it; a 0.5 to 0.21 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header. 0.22's members
  and rules are below.
- **An env entry lists the checkouts a session worked in (RFC 0001,
  env, since 0.22).** `EnvEntry.Checkouts` holds `Checkout`s, each a
  `Path` (relative to the entry's cwd, `.` for it, or a clean absolute
  path, POSIX, Windows drive or UNC; never a backslash in a relative
  one, nor `C:foo`), the
  `Repo` it belongs to, its `VCS`, its `Branch` and its `Upstream`
  (`Name`, `Revision`), each keeping members the format does not
  define, as `VCS` does, with `SetMember`. A nil list is no member, an
  empty one says no checkout is in force, and both write back as they
  read. The decoder takes the member where 0.22 defines it, in a file
  of any minor; any other form is kept as written in `Unknown`, among
  them a vcs without a system or with a null member, and a repo or
  branch that is the empty string. Every write refuses a path or repo
  out of form, a path listed twice, and a vcs naming no system. An
  append, which a store's read paths (Commit, Extend) do not run,
  also refuses a checkout at `.` whose vcs is not the entry's, compared
  by value with an absent dirty read as false (`ErrCheckoutVCS`, naming
  both), and an entry holding the member as written in `Unknown`
  (`ErrCheckoutsForm`): a 0.22 writer writes the typed member or none.
  `EnvEntry.SetGit` also sets the vcs of the checkout at `.`.
  `EnvEntry.Checkout(path)` finds one; `ValidCheckoutPath` is the form.
  A redaction reaches a checkout's strings as text and keeps its
  member names.
- **`CheckoutChanges(before, after)`** names what moved between two env
  entries, checkout by path: added, removed, revision, branch,
  upstream, dirty, and anything else as other, compared in canonical
  form. An entry with no checkouts member says nothing, so nothing
  moves into it; an empty list removes every checkout. Folded over a
  path's env entries it follows the session's worktrees, commits,
  switches and pushes.
- **No verifier check of checkouts.** A file raised from 0.21 may hold
  an env entry written before the raise with a checkouts member in any
  form, or a `.` checkout that disagrees, and nothing dates the entry,
  so `VerifyRecords` reports neither; the writer's refusals above are
  the rule.
- **`agentsession show` prints checkouts.** An env entry's summary
  counts its checkouts, and the moves from the last env before it on
  its path that carries the member follow on lines of their own; an
  env without the member shows none. The ATIF projection's
  `environment` record carries `checkouts`.
- **RFC: a redactor keeps checkout paths in form (Every redacted
  entry, 0.22).** A rewrite of a checkout's `path` or `repo` keeps an
  absolute one absolute and clean, a relative one in form, the paths of
  one list distinct and a shared repo shared. `RewriteStrings` applies
  the caller's function as before and does not enforce it.
- **A dotted header member is a request-shaping setting, a MUST NOT
  for anything else (RFC 0001, Header, 0.22).** 0.21 made it a SHOULD
  NOT and promised the next minor would tighten it. Nothing in the
  library writes or checks such members, so no code changes.

## v0.0.41 - 2026-11-16

- **An imported session declares its file's format (#304).** Every
  store's import (`cas`, `jsonl`, the `sqlite` module and
  `MemoryStore`, and so a `remote` server's) created the session with
  the header `Read` raises in memory, so importing a 0.9 file gave a
  session declaring `agentsession/0.21` before anything was appended:
  a reader of 0.9 refused it, a push carried 0.21, and `verify`'s
  early-0.9 note never reached an imported early 0.9 file. A store now
  creates an imported session with the `format` its file declares, and
  raises it on the first append, as it does a session a migration or
  an earlier writer left at an earlier minor. A file before 0.5, whose
  entries `Read` rewrites as a 0.5 file's, is now held at
  `agentsession/0.5`, where it took the format `Read` gives it (0.21,
  or 0.12 for a file holding a redaction member). RFC 0002 (Projection
  to JSONL) states the rule. `MemoryStore`'s imported session, which
  `Import` and `Open` return and the store shares, now reports the
  declared format in `Header().Format` until the store's first
  `Append` raises it; cas, `jsonl` and `sqlite` still return a session
  whose `Header().Format` is this package's and whose `DeclaredFormat`
  is the stored one. A known gap remains: a `remote` client's reads
  (follow snapshot, session info, the import response) and cas
  `Project` still report this package's format for a session stored
  at an earlier one. **Added: `ImportHeader`**, the header a store
  creates an imported session with. `storetest` gains the
  `ImportFormat` case and a `Backing` hook, which works around that gap
  for a client store. No format change.

## v0.0.40 - 2026-11-15

- **Dependencies:** `openresponses` v0.0.20, from v0.0.17, in the root
  and the `sqlite` and `otel` modules. The `sqlite` module takes
  `modernc.org/sqlite` v1.62.0, from v1.59.0 (SQLite 3.54.1, from
  3.53, with `modernc.org/libc` v1.80.1), and the `otel` module takes
  OpenTelemetry v1.47.0, from v1.46.0. Both declare Go 1.26, so the
  `sqlite` and `otel` modules now require Go 1.26; the root still
  requires Go 1.25, and CI tests 1.26 and stable. Behaviour: a SQLite
  lock wait (`busy_timeout`) and a commit now stop when the context is
  done and return the context's error; the store maps no `SQLITE_BUSY`,
  so nothing it reports changes. OpenTelemetry now limits attribute
  depth to 64 by default, which the store's flat attributes never
  reach. Supersedes dependabot #207, #209, #210, #289, #291, #296 and
  #297. Dependabot now has an entry for the `otel` module.

- **RFC 0001: a dotted header member is a request-shaping setting
  only (#299).** A header member named `<slug>.<name>` is a setting that
  shapes the requests the writer sends, and a reader comparing
  configurations reads it as one; a writer SHOULD NOT give that form to
  any other member, which is named `<slug>:<name>` instead, as
  namespaced entry types and members are. A SHOULD NOT in 0.21, since
  writers of 0.21 are released, and a MUST NOT at the next format
  minor. RFC text only; no format change and no API change.

- **A message quoting a sidecar reference no longer names a blob
  (#300).** `SidecarBlobs` matched `sidecar:sha256:<hex>` anywhere in an
  entry's line, so a hash quoted inside a message's text counted as a
  reference: an import or push reported a blob the store lacked
  unresolved, a cas push failed, and a sweep kept a blob nothing named.
  A sidecar reference is now a JSON string whose whole value is one, as
  RFC 0001's File section now says; neither the text inside a longer
  string nor a member's name is one. The library still looks for such
  strings in every member of every entry type, as it did. **Added: `SidecarBlobsIn`**, the same reading
  over any JSON value. cas (`BlobsNamedBy` and its push, fetch, verify,
  sweep and repair) and the `sqlite` module's sweep read references the
  same way. No format change.

## v0.0.39 - 2026-11-15

- **cas: a panic mid-change no longer leaves a held session stale
  (#287).** `SetHead`, `DeclareRecord`, `DeclareRecordAt`, `HandOver`,
  a receive (`Push`, `Fetch`, `Receive`) and a handover's clearing of
  the sender's mark log a record and then apply it to the held session.
  A panic between the two, which `net/http` recovers under `remote`,
  used to leave the handle serving the old head or mark, so a later
  compare-and-swap could succeed against a head the log had moved. Each
  now runs under the handle as `Write` does: a panic drops the handle,
  and the next call reads the session from its log.

- **export: an untyped sidecar image is sniffed, not written as
  `data:;base64,` (#292).** The ATIF projection rendered a sidecar blob
  the session holds with no type as `data:;base64,…`, which RFC 2397
  reads as `text/plain`. Such a data URL now names
  `application/octet-stream`, as RFC 0001's File section already asked,
  and an image part whose blob has no type takes its type from the
  bytes by WHATWG MIME Sniffing's image patterns: a PNG, JPEG, GIF or
  WebP exports as that image, and other bytes render as text naming
  `application/octet-stream`. The blob beside a written document keeps
  no type file. `InlineMedia` puts back a moved part with no
  `media_type` as `application/octet-stream`. A projection rule
  written into RFC 0001 after 0.21's release; no format change.

- **RFC 0001: request-shaping settings go in a slug-prefixed header
  extension (#293).** A writer SHOULD record each setting that shapes
  the requests it sends (a compaction budget, a context window, a
  tool-output cap), other than what a `config` entry records, as a
  header member named `<slug>.<name>`, such as `dax.context`, and a
  change during the session as a `custom` entry, `ns` the slug, whose
  `data` holds the new value under the same name. A reader that
  compares sessions' configurations SHOULD compare those members and
  changes. Such members are configuration, not secrets; a redactor
  treats them as text. RFC text only; no format change, since
  `Header.Extra` already keeps and writes back a header member this
  package does not define.

## v0.0.38 - 2026-11-05

- **Breaking (format): Format 0.21 (RFC 0001, draft 0.21).** `Format`
  and `FormatMinor` name 0.21, so a writer raises every file it appends
  to and a reader of 0.20 refuses it; a 0.5 to 0.20 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header. 0.21's members
  and rules are below.

- **Format 0.21: a copy may carry more trust labels than its source
  (#279).** `VerifyCopies` checks that a copy's `trust` holds every
  label of the entry it names, where it used to ask for the same
  labels, so a host can mark a copied item `untrusted` beyond its
  source. A copy that drops a label, or drops `trust` its source
  carries, is still refused with `ErrCopyMismatch`.

- **Format 0.21: a queued input keeps visible, trust and
  instructions_part (#278).** `QueuedEntry` gains `Visible`, `Trust`,
  `InstructionsPart` and `InstructionsLayers`, read by form in a file
  of any minor, and `Layers`. `Drain` and `Requeue` copy them, so an
  input still owed when a process stops keeps them across the resume.
  The redaction table keeps a queued entry's trust labels and defined
  layer sources, and a rewrite that merges its layers is refused with
  `ErrLayersMerged`. A queued entry's trust does not join `PathTrust`
  until the input is drained. `VerifyRecords` reports, with
  `ErrDrainMismatch`, a drained item that lacks or changes a member its
  queued entry carries. The ATIF projection carries them in the
  input's record under `queued`. New fixtures `queued-members` and
  `bad-queued-drain`.

- **Format 0.21: the trigger kind `human` (for agentturn#303).**
  `TriggerHuman` is the one trigger kind the format defines: a person
  sent the input. `WordsOf(e)` reads an item's or a queued entry's user
  message from its own trigger, as written in a file of any minor:
  `WordsPerson` when the kind is `human`, `WordsComposed` when it has
  another kind or the message names `instructions_part` or `from_link`,
  and `WordsUnclaimed` when it has no trigger, or for any other entry;
  an unclaimed message is never presented as the person's. A 0.20
  writer may have stamped `human` on a composed message, which reads as
  written. One that carries `human` beside `instructions_part` or
  `from_link` reads as composed, and a store takes it as recorded: a
  writer composing a new message does not write that pair, but a
  redaction, a copy or a rebuild of a session agentturn v0.0.37 wrote
  keeps it. The redaction table keeps the
  kind `human` as written on an item's source, a queued entry's and a
  run start's trigger, and `VerifyRecords` reports a drained item whose
  source differs from its queued entry's trigger, or that lacks it
  where the queued entry carries a member 0.21 defines
  (`ErrDrainMismatch`); a 0.20 drain without a source, valid then,
  passes.

- **Format 0.21: a compaction records that the fold was requested,
  and its instructions (#277).** `CompactionEntry` gains `Requested`
  and `Instructions`, read where 0.21 defines them in a file of any
  minor: `requested` true, and `instructions` a non-empty string beside
  it. A compaction with instructions and no requested is refused. Both
  are record members, left out of the context hash; `instructions` is
  text a redaction rewrites. The ATIF projection carries them under
  `agentsession` in the fold's step. New fixture `requested-fold`; the
  RFC's conformance list names the 0.21 fixtures.

- **Fix (format 0.21): `Continue` keeps the instructions parts, and
  their trust (#281).** The successor's first config wrote the
  instructions in force as one string, so a memory part labelled
  `untrusted` reached the successor with no label and its path's trust
  dropped it. It now writes the parts in force, each with its source and
  trust, when the path rebuilt every one, as RFC 0001 0.21 asks of a
  writer that composes instructions from a layer of known trust. New
  fixture `continued-parts`.

- **Fix: `Continue`'s summary carries the old path's trust.** The
  summary item was appended with no `trust`, though it is made from the
  old path, so an untrusted page the old session read reached the
  successor unlabelled. It now carries the old path's trust, as RFC
  0001 already asked of a summary made from a path.

- **Breaking: the ATIF export resolves and carries sidecar blobs
  (#280).** `ToATIF` wrote a sidecar session's image as its `sidecar:`
  URL, which no reader of the document can open, and `WriteATIF`
  copied no blob. `Options.Blobs` now reads a session's blobs
  (`StoreBlobs`, `DirBlobs`), and the export of a session whose header
  says `media: sidecar` resolves each `sidecar:` URL a visible part
  holds (an image's, a file's, a video's) to a data URL of its blob
  where it renders the part, before any hash, while the raw items keep
  the references the entry IDs hash over. Such a document names
  `media` under `agentsession` in its top-level extra. `WriteATIF` and
  `WriteDocument` take `WithBlobs` and, for a document naming that
  media, copy each blob a part URL of it references under
  `sidecar/<session>/` beside the document, with its `.type` file.
  Either refuses with `ErrBlobUnread` when it has no reader, cannot
  read a blob, or reads bytes that do not hash to its name. Text that
  quotes a reference is text: an inline session, or a sidecar
  session's message, mentioning one exports with no blob reader
  needed. `agentsession export` reads the blobs beside the file or
  from the cas store.

- **Feature: session search (RFC 0002 and RFC 0003, Search; #261).**
  `Search(ctx, store, Query)` finds the messages of a store's sessions
  that hold every word of a query, agentmemory RFC 0001's reference
  match: in each session the `message` items among its own entries on
  the path to its head, leaving out a fork's prefix, items marked
  `visible: false`, items carrying `instructions_part` and copied items,
  so each message is found once on each session's own path. A redacted
  session is a session of its own, so a message its redaction kept is
  found in it and in its original; `Query.OmitRedacted` leaves redacted
  sessions out. A `Query` takes the listing's
  `ListFilter`, sessions to exclude, roles, an entry time range, a limit
  and a read check; a `Hit` is the session, its name, the entry, time,
  role and a snippet. The entry time range is exclusive at both ends. `ScanSearch` is the reference scan over `List` and `Reader`;
  a store answering faster implements `Searcher`, which must answer as
  the scan does, and the store suite checks every store against a
  table. The remote server serves `POST /v1/sessions/search` under the
  `search` capability, over only the sessions the caller may read, and
  the remote client is a `Searcher`. Where the server serves no search,
  or the query carries `Readable`, the client answers `ErrUnsupported`
  unless made `WithSearchScan`, and then scans through `List` and
  `Read`. A server in front of a remote client advertises `search` only
  where it serves it: without an `Authorizer` it sends the search on as
  it came, and with one only over a client made `WithSearchScan`. No
  format change.
  An index may lag the store's writes (appends, head moves, sessions
  created, imported or pushed) by a bound it states, never a delete. On
  every store an empty query matches every message. The store suite's Search table tells an index
  from the scan by a limit on sessions searched that counts a session
  with no hit, sessions created at one instant, and the listing's
  filters; `storetest.Options.SearchOwnMatch` and `SearchSync` let a
  store that matches otherwise, or whose index lags, run it.

- **cas: a panic while opening, creating, importing, receiving or
  writing a session no longer leaves the session locked.** The store claims a
  session's handle, locked, before it opens or places the session, and
  a panic on the way (net/http recovers a handler's, so `remote`'s
  server over a cas store sees one as a failed request) left that
  handle claimed: every later call for the session, and `Close`,
  waited on it forever. Each claim now lets the handle and the
  session's lock go on every way out, a panic too, and the panic goes
  on to the caller unchanged. A panic rebuilding a held session after
  an exchange drops the handle, so the next open reads the session
  afresh. So does a panic while an append, `Sync`, a durable `ReadLog`
  or `Close` holds the session, which likewise left it locked.

## v0.0.37 - 2026-11-03

- **Breaking (format): Format 0.20 (RFC 0001, draft 0.20).** `Format`
  and `FormatMinor` name 0.20, so a writer raises every file it appends
  to and a reader of 0.19 refuses it; a 0.5 to 0.19 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header. 0.20 adds one
  redaction rule, a closed-set member kept as written, below.

- **Fix: a rewrite keeps closed-set members (RFC 0001 0.20, Every
  redacted entry).** `RewriteStrings`, `Rewriter` and so every redactor
  rewrote members whose value is drawn from a closed set, so a redactor
  matching "user" wrote `role:"[REDACTED]"`, and one matching
  "completed" or "start" left an entry that no longer decoded. The
  member table now fixes each while it holds a value of its set: an
  item's role, status and phase wherever an entry holds an item (an
  item, a queued entry, a result, a compaction's summary and pinned, a
  branch summary), a part's detail, a response's status, incomplete
  reason and error type, a config's and a checkpoint's `omit`
  reasoning, which the context algorithm reads, their reasoning effort
  and summary, text verbosity and extra's tool_choice, truncation,
  service_tier and each element of include, judged one by one, a run's
  phase, source and reason, a queued
  entry's mode, a decision's verdict and by, a workspace's kind, a
  link's rel and cancel, and an outcome's kind. A payload type, an
  item's, a part's, an annotation's, a text format's, a tool's or a tool
  choice's, is fixed whatever its value. Any other value of those
  members is text, as before.

- **Fix: `ConfigFromRequestParts` keeps each part whole.** It copied a
  part's `id`, `text` and `source` and dropped its `trust`, so a memory
  part a harness labelled `untrusted` was recorded as saying nothing,
  and every delta after it compared against a part without labels. Each
  part is now copied whole, its trust as a copy of the caller's, so a
  member a part gains later is not lost the same way. A delta already
  wrote a part whose trust alone changed; a test now holds both, read
  back from the file. A delta, the settings in force and the entry hold
  trust of their own, so changing the labels one hands back changes no
  other.
  **Breaking:** `ConfigFromRequestParts` refuses a part carrying a
  `Hash` or a `Keep`, or one the path could not rebuild: copied whole it
  would write a hash or a keep into a replacing config, where before it
  quietly dropped them.

## v0.0.36 - 2026-11-03

- **Breaking (format): Format 0.19 (RFC 0001, draft 0.19).** `Format`
  and `FormatMinor` name 0.19, so a writer raises every file it appends
  to and a reader of 0.18 refuses it; a 0.5 to 0.18 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header. 0.19 lets a
  `subsession` link name a child the host started by `spawn_id`, and
  names a redacted session's original by a keyed pseudonym, below.

- **A child the host started (RFC 0001 0.19, `link`; agentkit#109).** A
  `subsession` link may carry `spawn_id` in place of `call_id`, for a
  child no function call asked for, such as a memory pass after a turn:
  `LinkEntry.SpawnID`, `NewSpawnLink(session, spawnID)`, `NewSpawnID`
  (a UUIDv7) and `SpawnedSessionID(parent, spawnID)`, a UUIDv5 over
  `["spawn",<parent>,<spawn_id>]`. It is taken on a subsession link as a
  non-empty string of ASCII letters, digits, `_` and `-`, in a file of
  any minor, and kept as written otherwise. **Breaking:**
  `Session.Append` and `Prepare` refuse a subsession link carrying both
  members or neither (`ErrSpawnLink`), and `Append`, `Prepare` and
  `Commit` a `spawn_id` another link of the session carries
  (`ErrSpawnIDRepeated`); `VerifyRecords` reports both. A link with
  neither, as an earlier writer may have written, still reads and
  verifies. `VerifyLinks` compares the child's `spawned_by` with the
  link's `call_id` or `spawn_id`, and holds it absent for a link with
  neither; a cancel notice carries the link's `spawn_id`.
  `Callees` lists no subsession link without a `call_id`, since it
  belongs to no call.
  `DelegatedWork` counts a host-started child at the leaf the first
  entry after its link names in `parents`. The ATIF export carries such
  a link under `agentsession.subsessions` in the next step's `extra`, or
  the top-level one, with its `subagent_trajectory_ref`, and counts its
  cost. The cas exchange refuses a `spawn_id` the two stores' lines
  both carry, as it refuses a `call_id`. A rewrite leaves `spawn_id` as
  it leaves a `call_id`. RFC 0003 and `remote` carry a repeated
  `spawn_id` as `spawn_id_repeated` (409, `CodeSpawnIDRepeated`), and a
  link with both members as `bad_entry` with the reason `spawn_link`.

- **Breaking (format, API): a redaction names sessions by a keyed
  pseudonym (RFC 0001 0.19, The redacted session).** 0.18 derived a
  redacted session's `id`, and every reference a redaction rewrote, as
  an unkeyed UUIDv5 over the original's ID, so anyone holding a native
  session ID (the user's own `~/.claude` logs, the vendor) could confirm
  which published redaction was made from it. Now `redacted_from.session`
  is the original's pseudonym, the UUIDv8 of HMAC-SHA-256 under a key
  the holder of the originals keeps over the canonical
  `["agentsession/pseudonym","<id>","<profile>"]`, and the `id` and
  every reference derive unkeyed from it, so a reader still recomputes
  the `id` from the header. New: `Pseudonym(key, id, profile)`,
  `RedactionKeySize` (32) and `ErrRedactionKey`, which refuses an absent
  or short key: there is no default key and no unkeyed fallback.
  `NewRedactionNames(key, original *Session, profile)` derives one redaction's
  names: `ID`, `RedactedFrom`, `Redaction(id)` for any session it
  references, `Session` as a `Remap.Session` callback that re-points
  every reference whether or not its redaction is held, and
  `ReplaceIDs(ids)` for text, with `SessionIDsNamed(s)` reading the IDs
  to rewrite from the original alone. An ID is its own pseudonym only
  when it verifies as a redacted session's derived ID
  (`VerifiesAsRedacted`: the header under that ID carries `redacted`, a
  `redacted_from` with a profile, and the ID that `redacted_from`
  derives), the original's own by its header and any other through
  `WithResolve`, so a redaction of a redaction derives what 0.18 did for
  each ID it verifies. A `redacted` flag or a redacted entry naming an
  ID proves nothing: every other ID is keyed, a child a resumed
  redaction spawned natively and a native ID a 0.18 redaction left as
  written among them (its link is lost unless verified). A native
  original's reference to a verified redaction, as a fork of one names
  it in `parent_session`, keeps its
  ID. A `RedactionNames` never prints its key: `String`, `GoString` and
  `LogValue` name the original and the profile. `RedactedSessionID(pseudonym, profile)` keeps its signature and
  now takes the pseudonym: **redacted IDs change for every new
  redaction, and a redaction resumed under 0.19 starts a new session**.
  `CheckRedactedID` reports a redacted header whose `id` is not the one
  its `redacted_from` derives (`ErrRedactedID`), and `agentsession
  verify` notes such a file without failing it. `SpawnedSessionID`
  derives a host-started child's ID. `Original` and `Redactions` match
  `redacted_from` as written; `OriginalUnder(ctx, st, key, s)` and
  `RedactionsUnder(ctx, st, key, id)` find an original named by its
  pseudonym, under every profile, for the holder of the key. Losing the
  key means a redaction under it cannot be resumed. The storetest
  redactor redacts under a fixed key and rewrites quoted session IDs.
  `testdata/pseudonym.json` holds test vectors computed apart from this
  package, for another implementation to check against.

- **Fixtures for 0.19's redaction rules (RFC 0001, The redacted
  session, Every redacted entry).** `redacted-ids-original.jsonl` is a
  native session whose `env` path, tool output and answer quote its own
  ID and a derived child's; `redacted-ids.jsonl` is its redaction under
  the pseudonym vectors' key and profile, naming neither ID anywhere,
  its `id` and `redacted_from` the vectors', the link and the quoting
  text naming the child's redaction though the child was not redacted
  alongside, every response verifying; `bad-redacted-id.jsonl` is the
  same under another `id`, which `CheckRedactedID` reports.
  `verdict.jsonl` is a scan's verdict on it, an `outcome` in a fork at
  the judged entry naming a finding's kind and count, which a store
  holding only redacted entries refuses; storetest checks that by
  create, import and push.

- **Breaking (API): an entry reference into a re-pointed session must
  be mapped (RFC 0001 0.19, Every redacted entry).** `RemapRefs` refused
  only a `copied_from` entry left as written while its session was
  re-pointed; a `parents` element's entry in the same state, or either
  with no `Entry` callback, kept the original's entry hash inside the
  redaction. Each is now refused with `ErrUnmappedCopy`, whose meaning
  widens to cover them, an extension entry's `parents` included.

- **Breaking (API): a url link's session is text (RFC 0001 0.19, Every
  redacted entry).** The `session` of a `link` carrying `url` is the
  callee's ID in another system, not a reference: `RemapRefs` no longer
  re-points it or reports it unmapped, and `RewriteStrings` gives it to
  the rewrite as body text.

## v0.0.35 - 2026-11-03

- **Breaking (format): Format 0.18 (RFC 0001, draft 0.18).** `Format`
  and `FormatMinor` name 0.18, so a writer raises every file it appends
  to and a reader of 0.17 refuses it; a 0.5 to 0.17 file reads as it
  stands and no entry hash moves. The generated fixtures, the otel
  copies and the export goldens carry the new header. 0.18 lets an
  item's `instructions_part` be a list of layers, and tightens the rules
  for a converter rebuilding a session from an ATIF document, below.

- **Instruction layers as a list (RFC 0001 0.18, `item`; RFC 0002,
  context hash).** One message often carries several layers, as Claude
  Code sends CLAUDE.md and MEMORY.md in one reminder, and 0.17's
  `instructions_part` could name only one. It may now be a list of
  `{id, source}`, the layers in the order their texts appear in the
  message: `ItemEntry.InstructionsLayers`, beside the single object's
  `InstructionsPart`, at most one of them set, the form the line holds.
  `ItemEntry.Layers` reads either, the single object as a list of one. A
  list is taken on a message's entry in a file of any minor when it is
  not empty, each element is in the single form, and it names each layer
  once (no `id` twice, no `source` twice among elements with no `id`);
  any other list is kept whole as written, and the writer refuses one,
  one on another item, or both forms at once. Like the single form it
  is left out of the context hash, makes the item no input of its run
  (`PathInputs`), keeps each element's defined `source` through a
  rewrite with every `id` as text, and travels as written under
  `extra.agentsession` on the item's ATIF step. **Breaking for
  readers:** code that tells a composed layer by `InstructionsPart !=
  nil` misses a list; use `Layers() != nil`. Fixtures
  `instruction-layers-list` (every response verifying, the context hash
  the same session's without the member) and
  `bad-instructions-part-list` (an empty list, an `id` named twice), an
  export golden, and the redaction round trip over the new fixture.
  A layer carries no trust of its own: a writer carries each layer's
  known trust in the item's `trust` (RFC 0001 0.18, `item`).
  `RewriteStrings` refuses with `ErrLayersMerged` a rewrite that would
  make two layers of a list one, or an `id` empty, since the item would
  then read as a person's input; a redactor keeps them distinct.

- **ATIF read-back checks what a reader sees (RFC 0001 0.18,
  Projections/ATIF).** The export writes `extra.agentsession.visible`
  (`ExtraVisible`) on every step and at the top level of every
  document, embedded ones included: SHA-256 over the RFC 8785 canonical
  JSON of the step's, or the document's, visible fields
  (`StepVisible`, `DocumentVisible`, `VisibleHash`), computed over the
  document as the export built it, before its own redactors run, so a
  step a redactor at export changed fails its hash. A converter rebuilding an entry to the
  `id` the document names takes it as matching only when its step's and
  the document's hashes, recomputed, equal the recorded ones: the `id`
  covers the raw item, so a redaction made in the document's visible
  text alone, or an edit to a step's `model_name` or a tool definition,
  left every `id` matching and the rebuilt session read as redacted.
  A step's hash covers its `extra`, all but the hash itself, since it
  holds copies of entry text, queued items and decision args, that no
  `id` covers there. The document's hash covers its `extra` the same
  way, since a converter restores `redacted_from` and history members
  from it, and counts its steps, and `StepsInOrder` holds each
  `step_id` to its position, so a step duplicated, swapped or removed
  matches nothing. Every export golden gains the hashes. The whole path it
  needs before it restores the header's `redacted` and `redacted_from`
  reaches the leaf `extra.agentsession.leaf` names (`ExtraLeaf`; an
  embedded trajectory's `trajectory_id` is `session/leaf`, so a redacted
  child could never be restored by it), and every step names an entry;
  a step appended after the export is listed. The reference rebuild in
  `export`'s tests (`rebuildDocument`) does both, for agentimport's
  converter to follow, which has to adopt these rules (**breaking for
  converters**: a 0.17 rebuild restores headers 0.18 forbids). The
  documents under `testdata/rebuild` are its fixtures: `verified`,
  `visible-edit`, `appended-step`, `removed-leaf`, `embedded-child` and
  `media`, whose image `WriteDocument` moved to `images/`.
  `WriteDocument` now moves only a data URL in the one form
  `InlineMedia` writes back, `data:<media_type>;base64,` and padded
  standard base64, and leaves any other inline; `InlineMedia` puts a
  written document's media back inline from its files, as a converter
  does before it checks the hashes.

- **Breaking (ATIF cost totals and notes): a partly priced child is
  left out of the cost (RFC 0001, `link`, Cost across sessions).** A
  document's `total_cost_usd` and its notes can differ from v0.0.34's
  for the same session and price source. The export added the calls of a
  delegated session it could price and counted the session as priced
  when the price source could not price another of its calls, which
  understated `total_cost_usd` and said nothing. A child is now
  counted when every call of it that records usage is priced, as RFC
  0001 0.18's `link` says: a child with a call the price source cannot
  price is left out whole and counted in the note's "not read or not
  priced", and a call that records no usage adds nothing, so a child
  with no calls counts as 0 where it was left out. A call of the path
  itself the price source cannot price is named in a note ("excludes N
  model call(s) of this path") rather than skipped without a word.
  Fixtures `cost-priced` and its children `cost-priced-empty`,
  `cost-priced-partial` and `cost-priced-unpriced`.

## v0.0.34 - 2026-11-03

- **Format 0.17 (RFC 0001, draft 0.17).** `Format` and `FormatMinor`
  name 0.17, so a writer raises every file it appends to and a reader
  of 0.16 refuses it; a 0.5 to 0.16 file reads as it stands and no
  entry hash moves. The generated fixtures and export goldens carry the
  new header. 0.17 adds an item's `instructions_part`, defines four
  instruction `source` values, classes `legacy_id`, `normalised` and
  `redacted` as history members, and adds rules for converters and
  readers, below.

- **Instruction layers (RFC 0001 0.17, Instructions as parts and
  `item`; RFC 0002, context hash).** `LayerProduct`, `LayerAgentsMD`,
  `LayerAgentSkill` and `LayerAgentMemory` are the four `source` values
  the format now defines (`KnownLayer`), read in a file of any minor;
  an `agentsmd` part is one per file, its id naming the file.
  `ItemEntry.InstructionsPart` (`LayerRef`, `{id, source}`) marks a
  message the harness composed from a layer and sent as a message, as
  Claude Code sends CLAUDE.md: taken in the form 0.17 defines on a
  message's entry in a file of any minor, kept as written otherwise,
  and refused by the writer on any other item, with no `source`, or
  naming `agentsmd` with no `id`. It is a record member: the context
  hash leaves it out, a rewrite keeps a defined `source` as written on a
  part, an omitted part and an `instructions_part` (any other `source`,
  and every `id`, is text), and ATIF carries it under
  `extra.agentsession` on the item's step. Fixtures
  `instruction-layers` (every response verifying, the context hash the
  same session's without the member) and `bad-instructions-part`.
  An instructions part may carry `trust` (`InstructionPart.Trust`, the
  form an item's has): taken in that form in a file of any minor, kept
  by the hash and keep forms as `source` is, written with its text by
  `InstructionsDelta` when it changes, taken into `PathTrust` from every
  config entry and checkpoint, left out of the context hash, and kept
  as written by a rewrite. Fixture `instruction-trust`. The ATIF
  document's root `extra.agentsession` carries the path's trust as
  `trust`, so a part's labels survive `NoPassthrough`, as an item's do
  in its step. `export.RewriteStrings` is the string rewrite `Secrets`
  and `HomePaths` use, normalised records included, for a custom
  `RedactorFunc`.

- **History members (RFC 0001 0.17, Entry envelope and
  Projections/ATIF).** `IsHistoryMember` names an entry's history
  members, `legacy_id`, `normalised` and `redacted`, and
  `IsHeaderHistoryMember` a header's, `redacted` and `redacted_from`: a
  converter does not carry another entry's as its own, and keeps them,
  if at all, under its own namespace, except on an entry it rebuilds to
  the `id` the document names, header included, which is the exported
  entry itself. The context hash leaves out exactly these. The ATIF
  export already carried an entry's undefined members as written in the
  extra of its step, observation result or record; a test now holds it
  to that, with the meaning members under `extra.agentsession` and a
  response's history members in its body. The document's root
  `extra.agentsession.entries` (`ExtraEntries`) now maps each entry it
  maps, by id, to its `type`, `ts`, `parent`, `parents` and history
  members, and its `body`: every other member, but an item's `item`
  and a response's, which the steps carry, so an item of an agent step
  rebuilds too though its step merges its items' trust and undefined
  members; an observation result names its output's `entry_id`, so a
  converter can rebuild every entry to its id, check each hash, and
  restore the header's `redacted` and `redacted_from` when every entry
  verifies over the whole path (RFC 0001 0.17, #21 option B); a round
  trip of a redacted session is the reference. `NoPassthrough` drops the
  map and `Environment` drops env bodies and their `normalised`.
  `Secrets` and `HomePaths` drop a `normalised` record whose `was`,
  read as written or as JSON, or whose base64 `raw` bytes they would
  change, anywhere in the document; that entry then does not rebuild. A redactor keeps an entry's
  `legacy_id`, now a rule.

- **A path's inputs (RFC 0001 0.17, `run`).** `PathInputs` returns the
  inputs that drove a path, as a replay that sends them again rebuilds
  them: per run whose source is `input`, the user messages before its
  first response, leaving out a copied item, a peer's report and a
  composed layer, and keeping an item drained from a followup, a steer
  or a delivery before that response (one after it joined the run in
  flight, `NotInputSteer`); a resume's user messages are its own. Each
  turn's `LeftOut` says why (`NotInput*`), a message reaching the model
  mid-run among them, so a reader that cannot reproduce one where it
  stood can say so. On a path with no run entries it splits the turns at
  responses and reports that it did. Fixture `inputs`.

- **Cost across sessions (RFC 0001 0.17, `link`).** `ModelCalls`
  returns the model calls a path records, each priced at the model
  that served it or the one in force, as the ATIF export counts them
  (the export now uses it). The ATIF `total_cost_usd` adds the
  delegated work as `DelegatedWork` counts it, not the sum of the
  embedded documents' totals, so a child embedded at two leaves counts
  their shared prefix once; the notes say how many children were
  counted, excluded, or counted at a resume leaf. With no leaf named, a
  child is embedded at its resume leaf (`Session.Leaf`, which a branch
  or a leaf label moves), no longer at its last appended entry, and the
  reference's `extra` says `child_leaf` and `child_leaf_named`. `DelegatedWork` returns the sessions a
  path's `subsession` links delegated work to, as a reader that reports
  what the path cost counts them: once per session, cancel notices
  excepted, over the union of its paths to the leaf each link counts
  (`Leaves`): the leaf the call's output names in `parents`, or else
  the child's resume leaf (`Named` false), each entry once, with the
  child's own children by the same rule; a child it cannot read is `Unread`
  (`ErrChildNotFound`) and left out, and a callee in another system it
  does not hold is reported `Unread` too (`ErrChildElsewhere`). Peer callees, judges and forks are no
  delegated work. Fixtures `cost-children`, `cost-children-child` and
  `cost-children-grandchild`.

- **An `env` entry is a whole snapshot (RFC 0001 0.17, `env`,
  clarified).** `EnvInForce` returns the latest `env` on a path, whose
  members are all that holds: one it leaves out is not carried forward.
  `WorkingDir` takes its `cwd`, and the header's only before the first
  `env`. `Substitutions` returns the `env` entries after a response
  whose workspace differs from the one in force, the absent one
  included, as the OpenTelemetry projection already marks them. A
  `vcs.revision` that is an abbreviation is kept as written. Fixture
  `env-snapshot`: a `cwd`-only `env` after a response is a substitution
  to the absent workspace, one repeating every member is none.

- **Rules for converters (RFC 0001 0.17, no library change).** A writer
  that did not send the request it records, a converter among them,
  writes `request_hash` only after checking the rebuilt request against
  the source's record of it (Request hash). `failed` is written from
  what the harness or native record says, never inferred from an
  output's text or exit status (`item`). A converter documents the
  native members it carries that identify a person, account, machine or
  native session, and reports them by path and count without values
  (Conformance). `vcs.revision` SHOULD be the full identifier, and a
  reader resolves an abbreviation as the VCS does (`env`).

## v0.0.33 - 2026-11-02

- **Format 0.16 (RFC 0001, draft 0.16).** `Format` and `FormatMinor`
  name 0.16, so a writer raises every file it appends to and a reader
  of 0.15 refuses it; a 0.5 to 0.15 file reads as it stands and no
  entry hash moves. The generated fixtures and export goldens carry the
  new header. 0.16 adds the type file beside a sidecar blob and
  `omit.outputs.groups`, both below.

- **A sidecar blob keeps its media type (RFC 0001 0.16, File; RFC
  0002, Media; RFC 0003, Objects).** A writer that turned a data URL
  into a blob recorded `sidecar:sha256:<hex>` and lost the type, so a
  writer resuming the session could not rebuild the data URL its
  request must send. A blob is now stored with its type, outside every
  hash: the reference and every hash are as they were.
  `TypedBlobWriter.PutTypedBlob` stores a blob with its type and
  `TypedBlobReader.TypedBlob` returns it, as given, `""` for none; a
  reader uses `DefaultMediaType`, `application/octet-stream`, for a
  blob with none, and a store holds a blob given that type with none.
  A type once held never changes: the same bytes stored again with
  another type, or none, keep it, and a blob held with none takes the
  first type given. A type that is not one is `ErrBadMediaType`
  (`BlobMediaType` checks one, at most `MaxMediaTypeLen` bytes). The
  memory, jsonl, sqlite, cas and remote stores implement both
  interfaces: jsonl keeps `media/<hex>.type`, sqlite a `media_type`
  column on `blobs` (added on open), cas `mediatypes/<hex>`, and each
  sweep removes a type with its blob, so bytes stored again take the
  type they are then given. A projection writes `<hex>.type` beside the
  blob (`SidecarTypeName`), `ImportMedia` reads it
  (`ReadSidecarType`) and a type file that holds no type refuses the
  import, a cas push and fetch carry each blob's type
  (`cas.Closure.BlobTypes`), and over RFC 0003 a media upload's
  `Content-Type` is the type and a `GET` returns it, a blob with none
  as `application/octet-stream` and not marked immutable. The new
  interfaces sit beside `BlobWriter` and `BlobReader`, which are
  unchanged, so a writer typed against them, agentturn's `WithMedia`
  among them, and an interface of the same shape declared elsewhere, as
  agentredact's `BlobWriter` is, are satisfied as before. **Added:
  `TypedBlobWriter`, `TypedBlobReader`, `DefaultMediaType`,
  `MaxMediaTypeLen`, `ErrBadMediaType`, `BlobMediaType`,
  `SidecarTypeName`, `ReadSidecarType`, `cas.Closure.BlobTypes`.**

  A type is held per session too (RFC 0002, Media), and a store serving
  several principals holds it only so, since a type per blob let one
  principal learn whether another held some bytes and fix the type
  another's sessions resolve to. `SessionBlobTyper` sets and reads a
  session's types, the first kept and deleted with the session (memory;
  jsonl `media/sessions/<id>/<hex>.type`; sqlite `session_blob_types`;
  cas `sessions/<id>/mediatypes/<hex>`), and `SessionBlobReader`
  (`ReadSessionBlob`) reads a blob as a session holds it, falling back
  to the store's type for a library store. An import, a cas push and a
  fetch give the session the types they carry and leave the store's
  own. RFC 0003's server keeps an upload's type for its uploader, gives
  it to the session an append or an import naming the blob lands in, a
  fork its origin's, and a push's `media_types`, held blobs included;
  `GET /v1/objects/media/{hash}?session={id}` (`Client.SessionBlob`)
  answers that session's type, a plain `GET` the caller's own upload's,
  and every media `GET` carries `X-Content-Type-Options: nosniff`,
  `Content-Disposition: attachment` and `Content-Security-Policy:
  sandbox; default-src 'none'`. A type is what an RFC 2397 data URL
  carries: tokens, `;attribute=value` parameters, no space, quote or
  comma. sqlite checks a stored type on read. **Added:
  `SessionBlobTyper`, `SessionBlobReader`, `ReadSessionBlob`,
  `CheckBlobTypes`, `Client.SessionBlob`.**

- **Several placeholder texts for outputs (RFC 0001 0.16, Items left
  out of the context).** `omit.outputs` held one text for every output
  it listed, so a request sending a host's trim and a harness's
  quarantine under two texts could not be described and every later
  response went without a `request_hash`. `OmitOutputs.Groups`
  (`OmitOutputGroup`, written `"outputs":{"groups":[{"text","items"}]}`)
  sends each group's outputs with its own text; a group's items
  accumulate across deltas, and `Text`/`Items` stay the default group,
  read exactly as 0.14 and 0.15 read them. An entry is in one group at
  most: `Append` refuses an outputs that would put one in two
  (`ErrOmitOverlap`), and a reader takes such a member as changing
  nothing. `OmitDelta` writes what a group adds, `OmitOutputs.TextFor`
  gives an output's text (ATIF's `replaced` record uses it), a
  checkpoint carries the groups, and leaving entries out removes a
  group it empties, then an emptied `groups`, `outputs` and `omit`,
  and leaves a malformed `outputs` as written. A `text` present writes
  the default group, `""` beside `groups` included; a `groups` element
  holding anything but `text` and `items` is malformed; a `replace`
  starts the groups afresh, so it may move an entry to another group.
  Fixtures `outputs-groups` and `bad-outputs-overlap`, the latter with a
  hashed response after its bad line. **Added:
  `OmitOutputs.Groups`, `OmitOutputGroup`, `OmitOutputs.TextFor`,
  `ErrOmitOverlap`.**

## v0.0.32 - 2026-11-02

- **Format 0.15 (RFC 0001, draft 0.15).** `Format` and `FormatMinor`
  name 0.15, so a writer raises every file it appends to and a reader
  of 0.14 refuses it; a 0.5 to 0.14 file reads as it stands and no
  entry hash moves. The generated fixtures and export goldens carry the
  new header. 0.15 takes in the members, the record entry type and the
  rules below.

- **Copied context (RFC 0001 0.15, `item`; agentturn#237, #243).** An
  item entry may carry `copied_from` (`ItemEntry.CopiedFrom`, a
  `*CopiedFrom` with `Session` and an optional `Entry`): the item was
  taken from another session's conversation. A function call carrying
  it is a copied call (`Call.Copied`): no call of this session, never
  one of a run's calls, never pending (`PendingCalls` leaves it out),
  `CallUnknown` rather than `CallNeverStarted` with no output, and no
  records promise covers it. `Append` refuses a dispatch or a decision
  naming one (`ErrCopiedCall`), an output for one that is not marked
  copied, an item copied from its own session, and a copied item
  carrying `response` (`ErrBadCopiedFrom`);
  `VerifyRecords` reports each. The context hash leaves the member out;
  `RemapRefs` maps its `entry` as a reference into its `session`, and a
  `Rewriter` that changes a copied item removes its `entry` unless
  `Rewriter.Alongside` says the source session is redacted alongside,
  when the remap points it at the source's redaction. ATIF marks
  copied steps `is_copied_context` with no `model_name`, metrics or
  `llm_call_count`, carries `copied_from` under `extra.agentsession`, and
  counts no copied step in `total_steps`; otel gives a copied call no
  tool span. Fixtures `copied`, `copied-answer` and `bad-copied-*`, with
  ATIF goldens. A copied item naming an entry carries that entry's
  `trust`, and `Session.VerifyCopies`, given the source session, reports
  a copy whose item or trust differs from the entry it names
  (`ErrCopyMismatch`). **Added: `CopiedFrom`, `ItemEntry.CopiedFrom`,
  `Call.Copied`, `ErrCopiedCall`, `ErrBadCopiedFrom`,
  `Session.VerifyCopies`, `ErrCopyMismatch`, `Rewriter.Alongside`,
  `ErrUnmappedCopy`.** `RemapRefs` refuses a copy whose session it
  re-points and whose entry it leaves as written (`ErrUnmappedCopy`).
  `VerifyCopies` resolves each source session once, and its resolver
  must apply the caller's read rights.

- **Delivered inputs (RFC 0001 0.15, `queued`; agentturn#244).** A
  `queued` steer may carry `deliver: true` (`QueuedEntry.Deliver`): an
  input that arrived on its own time and must reach the model, for
  which a harness starts a run when none takes it. `PendingQueued`
  returns an owed delivery with the field set, so a resume can tell it
  from a plain steer. A writer refuses `deliver` on a follow-up; a
  reader keeps one there, or not `true`, as written. `NewDelivery`
  builds one, and `QueuedEntry.Requeue` writes an input again after a
  run end closed it, `deliver` included. ATIF carries `deliver` in the
  `queued` record; the CLI describes the entry as delivered. Fixture
  `delivered`, with its ATIF golden. **Added: `QueuedEntry.Deliver`,
  `NewDelivery`, `QueuedEntry.Requeue`.**

- **A call's result before its output (RFC 0001 0.15, `result`;
  agentturn#273).** A new record entry, `result` (`ResultEntry`,
  `TypeResult`), records that a call's tool returned before its output
  could join the path, as inside a parallel batch appended in the
  model's order. A call with a result after its last dispatch and no
  output has returned: `Call.Returned`, `CallReturned` ("returned"),
  `Call.Result`; `InFlight` is false for it, so a resume after a crash
  appends `ResultEntry.Output()` and runs nothing again. `Append`
  refuses a result that follows no open hand-off of its call
  (`ErrBadResult`), a dispatch or a decision other than an answer after
  one (`ErrCallReturned`), and an output after one, with no answer
  between, that differs from its item (`ErrResultMismatch`);
  `VerifyRecords` reports each. ATIF carries the result under
  `calls[call_id].result`, with its item when the document holds no
  output for the call; otel ends a hand-off's span at its result and
  reads a cut call as returned. Fixtures `returned` and `bad-result-*`,
  with an ATIF golden. **Added: `ResultEntry`, `TypeResult`,
  `NewResult`, `Call.Result`, `Call.Returned`, `CallReturned`,
  `ErrBadResult`, `ErrCallReturned`, `ErrResultMismatch`; otel
  `EventResult`, `AttrResultFailed`.**

- **Leaving a call out takes its custom entries (RFC 0001 0.15,
  Redaction, Leaving entries out; agentturn#261).** A redactor that
  leaves out a call leaves out every `custom` entry whose `call_id`
  names it, as it does the call's dispatches, decisions, results and
  links; nested calls recorded as `custom` entries, such as
  `agentturn:nested_call`, go with the call that made them. The rule
  binds redactors; nothing in this library leaves entries out.

- **Trust (RFC 0001 0.15, `item`, `result`, `compaction`,
  `branch_summary`; #263).** An item, a result, a compaction and a
  branch summary may carry `trust` (`*Trust` with `Reads`; labels
  `TrustUntrusted` and `TrustPrivate`, others kept as written and read
  as untrusted by `Trust.Untrusted`). A path's trust is the union over
  it, items left out or sent as placeholders included and folds
  included: `PathTrust`, `UnionTrust`, and `Context.Trust`, so the
  context after a fold still reports an untrusted output the fold
  replaced. `ResultEntry.Output` carries the result's trust. The context
  hash leaves the member out; `RewriteStrings` leaves its labels as they
  are. ATIF carries it under `extra.agentsession` on the step or
  observation, the fold's system step and the result record. Fixture
  `trust`, with its ATIF golden. **Added: `Trust`, `TrustUntrusted`,
  `TrustPrivate`, `UnionTrust`, `PathTrust`, `Context.Trust` and the
  `Trust` fields of `ItemEntry`, `ResultEntry`, `CompactionEntry` and
  `BranchSummaryEntry`.**

## v0.0.31 - 2026-11-01

- **ATIF: what each step's own request left out, cost with subagents,
  a call's records with the call, and calls counted by attempts (RFC
  0001 0.14, Projections/ATIF and `custom`).** Each agent step carries,
  under `extra.agentsession`, `request_omitted` and `request_replaced`
  from its response's request context, so after a model switch a step
  no longer reads as sent the leaf's prompt (#223). A `custom` entry
  whose `call_id` names a call with an agent step travels under that
  step's `calls[call_id].custom` (#224). With subagents embedded, the
  root's `total_cost_usd` adds each embedded document's, and the notes
  say so and name what is left out; token totals and `total_steps` stay
  the path's (#220). `total_steps` counts a response as its `attempts`
  and a `custom` entry's usage as the `attempts` beside it, so it equals
  the agent steps' `llm_call_count` plus the other model calls (#225).
  The 0.14 members project too: `failed` and `from_link` under
  `extra.agentsession`, a withdrawal's `withdrawn` in its decision
  record, and a placeholder as `replaced` with the item as `sent`, which
  `Items` reads; each placeholder record carries the text its request
  sent. **Added: `CustomEntry.Calls`, `PathRequestContext`,
  `ExtraRequestOmitted`, `ExtraRequestReplaced` and `ExtraReplaced`.**
  ATIF goldens for `withdrawn`, `late-report` and `placeholders`.

- **Member names that are data reach a redactor (RFC 0001 0.14, Every
  redacted entry).** A member name is data in an `env` entry's `files`
  and `tools`, and at any depth in every object whose members the
  format does not define: a `custom` entry's `data` but for the
  `usage`, `model` and `attempts` the format defines there, an
  `outcome`'s `details`, a `decision`'s `args`, the values of a
  config's or a checkpoint's `extra`, whose own keys are request member
  names, the value of any member the format does not define, and an
  extension entry's body, its own names included. **Changed:
  `RewriteStrings`, `Rewriter` and `RewriteHeaderStrings`** give f those
  names, found from the type that decodes the entry, and refuse two
  names made one, or an extension entry's name made one its envelope
  holds, with `ErrKeyCollision`; names in objects the format defines,
  and in items, stay as written. A path keying a `custom` record, such as
  Claude Code's tracked file backups, is now redacted rather than
  refused. (#252)

- **A Rewriter reports the parts whose hash it kept (RFC 0001 0.14,
  Every redacted entry).** A redactor MUST NOT write an instruction
  part, or an omitted part's `of`, under an original hash whose text or
  entry it cannot resolve on the path; it writes the part as text of its
  own, such as placeholder text, and the responses after it carry no
  `request_hash` or a recomputed one, or it does not redact the entry.
  **Added: `Rewriter.Unmet`, `UnmetPart` and `Rewriter.LeftOut`**:
  `Unmet` names each part a `Rewriter` wrote that its path cannot
  rebuild, a hash whose text no part in force on the path holds or a
  keep over parts none put in force, by entry, pointer and part ID,
  never by hash or text, so a redactor refuses before it commits rather
  than finding the part with `ContextAt` afterwards. A redactor tells
  the `Rewriter` which entries it leaves out with `LeftOut`, so a text
  only a left-out entry held is not taken as met. The entry and part ID
  are the original's, not to be logged. An
  unmapped `of` is in `RemapRefs`' `Unmapped`, as before. (#251)

- **A header's text, rewritten from one table (RFC 0001 0.14, The
  redacted session).** In a redacted session's header `cwd`, `harness`
  and every member the format does not define are text; `type`,
  `format`, `created_at`, `payload`, `records`, `media`, `redacted` and
  `redacted_from` are the redaction's to write; `id` is derived; `base`
  and `parent_session` are references; `spawned_by` is a `call_id` and
  changes only in step with the call IDs. **Added:
  `RewriteHeaderStrings`**, driven by a header member table beside the
  entry table `RewriteStrings` and `RemapRefs` use, so a redactor no
  longer walks `Header.Extra` itself. (#250)

- **What leaving entries out means, member by member (RFC 0001 0.14,
  Leaving entries out).** A left-out entry's place is the placeholder
  covering it, or else the nearest entry kept above it; a member naming
  one predecessor (`parent`, a label's, an outcome's or a `judged_by`
  link's `target`, `from`, `of`) names that place, and `first_kept` and
  `images`' `before`, which bound a range from below, name the first
  entry written after it. A member listing entries, or recording where
  an item came from (a `parents` element, an `omit` or `outputs` item,
  `queued_from`, `from_link`), loses the entry. A call's dispatches,
  decisions, outputs and links go with it, a cancel notice with the
  link it names, a drained `queued` entry with its item, a run end is
  recomputed or left out, and a pin follows its source. Two rules
  tighten: a redactor that changes a pin's source changes the pin, and
  `first_kept` names an entry before its compaction, with a placeholder
  written when a redaction leaves every entry from it out. **Added:
  `ErrNoPlace`, `Remapped.Dropped`, `Remap.Bound` and `Remap.Base`**; a `Remap`
  callback that returns an empty ID says the entry was left out with
  nothing in its place, and `RemapRefs` removes the members listing it,
  removes a list it empties and an `omit` left naming nothing (an empty
  one would clear what is in force), points `parent` at the root, or
  at `Remap.Base` in a file with a base, and a `leaf` label's `target`
  at the root, and refuses any other member with `ErrNoPlace`. `Remap.Bound` maps `first_kept` and `before`, so they
  never name the entry above a left-out one that `Entry` returns. (#253)

- **Which form a sidecar session's request hash covers (RFC 0001 0.14,
  Request hash).** The request as recorded, each `sidecar:` URL as the
  item holds it, which is the only form a reader can rebuild; a writer
  resolves the URLs to the blobs' bytes before sending and never sends
  one to a provider. This is what the library already computed;
  `RequestHash` says so, and a test holds it. (#5)

- **Two conformance fixtures for rules nothing measured (RFC 0001,
  Conformance).** `refold.jsonl` has two compactions on a path, the
  second restating one pin and dropping the other, so a reader that
  applies every compaction rather than the last rebuilds requests that
  do not verify; `no-response-id.jsonl` has a response with no
  `response_id` right after a user message, so a reader that matches an
  absent `response` to an absent `response_id` takes that message for
  its output. Both have context and ATIF goldens. (#51)

- **A resume that wrote only record entries is accepted as written
  (RFC 0001 0.14, `run`).** 0.11 accepted a run written `resume` whose
  segment held nothing; a resume that replayed a child's link or a
  hook's annotation and was then refused or cut still read as the shape
  of an input, and `VerifyRecords` reported `ErrSourceMismatch`. Now a
  segment holding no entry in context and no dispatch or decision is
  accepted, in a file of any minor. **Changed: `Run.Empty`** reports
  that shape: record entries no longer make a segment
  other than empty; a `response`, a model call that took nothing up,
  still does, since that is an input's retry. Conformance fixture
  `record-resume.jsonl`. (#229)

- **Placeholders for a tool output or a screenshot (RFC 0001 0.14,
  Items left out of the context and Context building).** `omit` gains
  `outputs`, `{"text": t, "items": [ids]}`, which sends each listed
  entry's function call output as `t`, and `images`, `{"keep": n,
  "placeholder": t}` or `{"before": id, "placeholder": t}`, which sends
  every `input_image` part but the last n, or every one before an
  entry, as an `input_text` part holding `t`. Both apply after `items`
  and `reasoning`, the request hash covers the result, and a
  compaction's checkpoint carries them, so a loop that clears old tool
  results or prunes screenshots records a request that verifies.
  **Added: `Omit.Outputs`, `Omit.Images`, `OmitOutputs`, `OmitImages`,
  `Context.ReplacedItems`, `ReplacedItem`, `OmitOutputsReason` and
  `OmitImagesReason`**; `Settings.OmitDelta` writes both, and `Verify`
  reports a hash over the unedited request as `ErrOmitDivergence`. A
  member in another form is kept as written and replaces nothing.
  `outputs`' `items` and `images`' `before` name entries, so `RemapRefs`
  re-points them. Conformance fixture `placeholders.jsonl`, with
  context goldens for it and the other 0.14 fixtures. (#262)

- **An item names the peer link whose late report it carries (RFC 0001
  0.14, `item`; RFC 0002, Entries and the context hash).** A peer whose
  work outlives its call answers later, as an input the harness
  appends; `from_link` on that item names the `peer` link, by ID. It is
  provenance: the call is answered by its own output as before, the
  member reaches no request, and the context hash leaves it out, as it
  leaves out `queued_from`. **Added: `ItemEntry.FromLink` and
  `ErrBadFromLink`**, which `VerifyRecords` returns for a `from_link`
  naming no peer link before the item, a cancel notice included.
  `RemapRefs` re-points it, so migration and redaction rewrite it.
  Conformance fixtures `late-report.jsonl` and `bad-late-report.jsonl`.
  (#248)

- **A failed call, and a withdrawn hand-off (RFC 0001 0.14, `item` and
  `decision`).** An output's entry may carry `failed: true`: the tool
  reported failure, or the harness gave the call up. **Added:
  `ItemEntry.Failed` and `Call.Failed`**; the call is completed all the
  same, the member reaches no request, and the context hash (RFC 0002)
  leaves it out. A writer that wrote a call's
  `dispatch` and then did not hand it to its tool writes a `reject`
  carrying `withdrawn: true` directly after it among the call's
  entries; a reader reads that hand-off as never made, so the call is
  never started when it has no other dispatch, and may be dispatched
  again. **Added: `DecisionEntry.Withdrawn`, `NewWithdrawal`,
  `Call.Withdrawn` and `Withdrawal`, and `ErrBadWithdrawal`** (wire
  reason `bad_withdrawal`), which `Append` returns for a withdrawal
  anywhere else; a reader reads one found elsewhere as a plain reject.
  A withdrawal holds on its own path: `Session.Dispatches` still lists
  the dispatch it withdraws, which another branch may have handed off,
  and a path without the withdrawal reads it as any dispatch elsewhere. otel ends a
  withdrawn hand-off's span at its withdrawal, without an error, with
  call state `withdrawn` (`CallStateWithdrawn`, `AttrWithdrawn` on the
  decision event), and gives a failed call's span an error status. A
  conformance fixture, `withdrawn.jsonl`, holds both. (#264, #226)

- **Format 0.14 (RFC 0001, draft 0.14).** `Format` and `FormatMinor`
  name 0.14, so a writer raises every file it appends to and a reader
  of 0.13 refuses it; a 0.5 to 0.13 file reads as it stands and no
  entry hash moves. The generated fixtures and export goldens carry the
  new header. 0.14 takes in the universal root and `env.workspace`'s
  `host` and `instance` (#265), and the members and rules below.
  **Changed: `Workspace` has `Host` and `Instance` fields**, taken from
  a member holding a non-empty string in a file of any minor; one in
  another form stays in `Unknown` as written. `Workspace.SetMember`
  sets the fields for `host` and `instance`, and refuses a value that
  is not a non-empty string. A caller that read `Unknown["host"]` reads
  `Host`.

- **Naming a blob grants nothing (RFC 0002, Media; RFC 0003, Objects,
  Writing, Import and Security considerations).** The remote server
  counted every `sidecar:` URL in a session as a blob that session
  reached, so a caller who appended `sidecar:<hash>` to a session of
  his own, or imported a file with no sidecar header naming it, could
  then `GET` another tenant's blob, and on `cas` an append's
  `unresolved` said whether the store held a hash. Now an append, an
  import (whatever the file's `media`) and a push that name a blob the
  caller did not upload and cannot read through a session are refused
  with `missing_object`, exactly as for a blob nobody holds, decided
  without asking the store about the blob, over every store the server
  takes (memory, jsonl, sqlite and cas). Over the wire an append naming
  a blob the caller cannot reach is refused where it was accepted with
  the blob unresolved: upload it first. `remote.Client`'s append then
  matches `ErrMissingObject` and `agentsession.ErrNoBlob`. This guards
  new writes only: reach is still read from what sessions name, so a
  session that already names another principal's blob, as one could be
  written through a v0.0.30 cas server, keeps reach to it for every
  reader of that session. An operator who needs to revoke it removes
  those sessions.

- **An import endpoint, and a push that asks first (RFC 0003, Import
  and Exchange).** `POST /v1/sessions/import` takes an RFC 0001 file
  with exchange scope, authorized as a create of its session, and hands
  it to the store's import, committed before the 201, so a server over
  memory, jsonl or sqlite can take a session whole, a redacted one
  among them; a sidecar session's blobs are uploaded first, and one the
  server cannot find for the caller is `missing_object`, admitting
  nothing. **Added: `remote.Client.Import` and `ImportMedia`**, so the
  client is an `agentsession.Importer`; a missing blob matches
  `agentsession.ErrNoBlob` as well as `ErrMissingObject`. `POST
  /v1/sessions/{id}/push?check` is the push's pre-flight: the
  session-level refusals that need no object, or 204, storing nothing.
  **Added: `remote.Client.CheckPush` and `cas.Store.CheckPush`.**
  `remote.Push` checks first, so a push of an original to a server that
  holds only redacted entries uploads nothing, and the server makes the
  same check at the push before it looks for an object. Both hold a
  fork's media only to an origin the caller may read: the
  `parent_session` named and the session holding the base are
  authorized first, and one the caller may not read is as one the
  server does not hold, so `bad_base` reveals nothing of another's
  session; the origin is the first session holding the base the
  caller may read, so one passed over never lets a fork's media go
  unchecked. An import and a create over the wire, on every store, find
  a fork's origin the same way: **Added: `agentsession.WithReadable`
  and `ReadableIn`**, a
  context the server gives the store, which `MemoryStore`, `jsonl`,
  `sqlite` and `cas` consult when they look for an origin, passing over
  a session the caller may not read, and ask it holding none of their
  own locks, so an authorizer that reads the store does not deadlock;
  so an import of a fork of a base
  held only in another's session is taken as one of a base nobody
  holds, its refusal never names that session, and a created fork's
  `parent_session` never does either. A fork whose base only a prefix
  holds is now held to that session's media at import, as a create
  already was. The remote
  conformance suite now imports through the endpoint. (#241, #244)

- **Blobs no session names are swept on every store (RFC 0002, Deletion
  and retention; RFC 0003, Objects).** A media upload to a server over
  memory, jsonl or sqlite was kept for good, so a principal with write
  scope could store any number of blobs nothing names. **Added: the
  root `BlobSweeper` (`SweepBlobs`)**, implemented by `MemoryStore`,
  `jsonl.Store` and `sqlite.Store` (a `stored` column in `blobs`): it
  removes each blob no session names, prefixes included, older than the
  grace, and never one a write it races names: memory and sqlite sweep
  in one step no write interleaves with, and in jsonl an append or an
  import naming a blob restarts its grace first, as storing it again
  does on every store. The remote server runs it over such a store, at
  most once a grace, from a media upload, with twice its upload grace,
  so a write admitted on an upload near the grace's end still lands
  before its blob can go, and publishes `upload_grace_ms` whenever it
  takes media. `cas` collects
  blobs in its `Sweep`, as before.

- **Every store holds sidecar blobs, and an import takes them (RFC 0002,
  Media and Projection to JSONL; RFC 0003, Objects).** **Added: the
  root `BlobWriter` (`PutBlob`) and `BlobReader` (`Blob`, `ErrNoBlob`)**,
  implemented by `MemoryStore`, `jsonl.Store` (a `media/` directory
  under the root, one file per blob named by its hex digest),
  `sqlite.Store` (a `blobs` table), `cas.Store` and `remote.Client`
  (over `PUT /v1/objects/media/{hash}`). **Added: `MediaImporter`,
  `ImportMedia`, `SidecarBlobs`, `SessionBlobs`, `ReadSidecarBlob`,
  `ErrBlobMismatch` and `ErrNoBlobWriter`.** `ImportMedia` imports a
  file with its sidecar directory as an `fs.FS`: each blob the items
  name is verified and stored, one the directory lacks is returned
  unresolved, and one that fails its name refuses the import.
  `cas.Store.ImportMedia` packs the blobs with the session; `Import` of
  a sidecar session took no blobs. The remote server takes a media
  upload with write scope as well as exchange scope, serves media over
  a store that holds blobs and keeps no other objects, publishes a
  `media` capability, and refuses a sidecar session with `unsupported`
  over a store that holds no blobs. `cas.Store.Blob` of a blob the store
  lacks matches `ErrNoBlob`. (#254, #245)

- **One damaged ref stops only itself in `cas` (RFC 0002, Refs,
  Verification and "A log per session").** A ref whose file or log's
  last record does not read failed `ListRefs` for every ref, every
  `Sweep`, and every creation of a ref, while `Verify` said nothing.
  Now `ListRefs` yields the damaged ref by name with its error and goes
  on, a creation counts its name as held, and a sweep keeps what it
  last named. `Verify` reads every ref and every record of its log and
  reports a damaged one as **`KindRef`**, naming it in the new
  **`Problem.Ref`**. **Added: `Store.RepairRef`** (and
  `agentsession repair <cas-root> -ref <name>`), which keeps the
  damaged log as `logs/refs/%damaged-<ref>-<time>`, reported by
  `Verify` until removed, and restarts the log from the ref's target
  as `ResolveRef` reads it: an update or a creation the log records and
  the file never caught up with stands, where it was reverted or lost.
  `Sweep` removes the `%tmp-*` files a crash leaves in `refs/` and
  `logs/refs/` once older than its grace, and `Verify` reports them as
  leftovers. (#218, #219)

- **A ref never pins working state (RFC 0002, Refs and Durability).**
  `cas` and `jsonl` commit the session holding an entry a ref update
  pins before the ref is written: `cas` commits the append, a held
  session's working state or another process's lazy objects and log,
  and refuses when it cannot; for an entry a crash took and the session
  appended again, it commits through the latest append, and so does a
  fork of it; `jsonl` fsyncs the session's file. A ref whose pinned
  entry the session no longer holds, as one written before this could
  be left after a power cut, now resolves to its target with
  `ErrNoEntry`, in `cas` and `jsonl`, where it returned the lost entry
  with no error, and a `cas` sweep keeps nothing for it where it failed
  on every run. (#217)

- **The universal root (RFC 0001 Terminology; RFC 0002 Sessions,
  Append, Head; RFC 0003 Writing).** Every session hangs from one root,
  shared by all, which `parent: null` spells on the wire; a session is
  one tree, an entry with a null parent is a first entry, and what was a
  second root is a branch at the root. The head may rest on the root,
  the empty context, which replaces "no head": `HeadStore.SetHead`
  takes `""` for the root as expected and as target in every store and
  the remote client, a session with a base excepted (`ErrNoEntry`), and
  the next append with no parent continues from it. A file store records
  it as a `leaf` label whose `target` is `null`, which a reader honours
  (RFC 0001 0.14); `LabelEntry` writes an empty `Target` as `null`. Over
  the wire `null` is the root in a head move's `expected` and `to`; a
  move with no `to` is still `head_target`. No line and no hash moves.

- **A branch leaves the head in place across a reopen in `jsonl` and
  `sqlite` (RFC 0002, Head).** Both keep a session's head only in its
  lines, which a reader resolves to the newest line under the `leaf`
  label in force or the last line, so a branch, a root among them, read
  back as the head. After such an append they now append a `leaf` label
  for the head, in the entry's write and sync (jsonl, the label ahead of
  the entry, so a torn tail loses the entry and not the label) or its
  transaction (sqlite). **Added:
  `Session.LeafMarkNeeded`**, the label a store of lines appends, or nil.
  A follower of such a store sees the label after the branch.
  (#201, #256)

- **Added: `Releaser`**, the root interface for a store that holds the
  sessions it opens, implemented by `jsonl.Store`, `cas.Store`,
  `sqlite.Store` and `remote.Client`; the remote server lets a store's
  hold go through it when a lease ends. **Changed: `sqlite.Store.Release`
  returns an error (breaking)**, the failure to delete the hold, which
  it dropped; its old signature missed the server's assertion, so a
  server over SQLite never let a session's hold go when a lease ended.
  `sqlite.Store` now asserts `agentsession.Follower`, which it
  implemented. (#257)
- `jsonl.Store.Append` and `sqlite.Store.Append` say that the session
  holds the caller's entry itself once they return. (#255)

- **Fixed: a member the format does not define inside a `parents`
  element survives a commit.** `EntryRef` keeps such members and writes
  them back, as RFC 0001 requires of every object it defines, so an
  extension entry whose `parents` element carried one no longer lost it
  on `Commit`, `Append` or a migration, which changed its `id`. The
  conformance fixture `parents-extra` holds an extension entry and a
  core entry with one, and RFC 0001's Conformance list names the case.
  (#239)

- **A session continues once, and continuing a named session follows
  its chain (RFC 0002, Refs and continuation; RFC 0001, `link`).** A
  session holds at most one `continued_in` link, and a writer continues
  the session at the end of the chain from a ref's target, moving the
  ref by compare-and-swap from its literal target. **Changed:**
  `Continue` refuses a session that already holds a `continued_in` link
  with `ErrSuperseded`, and every store refuses a second `continued_in`
  link naming another successor with it, checked in `Session.Prepare`
  under the lock the store appends under, so two concurrent `Continue`
  calls land one link and the loser deletes its successor;
  `MemoryStore` now serialises its appends to make that one step. And
  `ContinueRef` continues the session
  `ResolveCurrent` finds rather than the ref's target, which forked the
  chain when the ref was behind. **Added: `remote.CodeSuperseded`**
  (`superseded`, 409), RFC 0003's code for that refusal, which was a
  `store_fault`. (#222)

- **Every store offers the head compare-and-swap, durable on request
  (RFC 0002, Head; RFC 0003, Writing).** RFC 0002 asked it of every
  store while RFC 0003 let a store without a durable head refuse
  `durable: true` as `unsupported`; that carve-out is gone. A store that
  keeps sessions as RFC 0001 files, or its head only in its entries,
  moves the head by appending a `leaf` label for the target under its
  lock after the compare. **Added: `HeadStore`**, with `ErrHeadMoved`
  and `ErrHeadTarget`, implemented by `MemoryStore`, `jsonl.Store`,
  `sqlite.Store`, `cas.Store` and `remote.Client`, and
  `Session.HeadLabel`, the compare and the label a file store appends.
  A store set to hold only redacted entries offers it too: redaction is
  a property of what was run over an entry's content, and RFC 0002's
  Redacted sessions now applies a redacted-only store's check to
  entries carrying content, not to a `leaf` label holding nothing beyond
  its target, which must name an entry of the session. **Added:
  `HeadMove`**, which `CheckRedacted` passes, and `CheckRedactedIn`,
  which checks an entry against the session it joins; a redacted-only
  store now takes such a label by `Append` too. The store
  suite gains a `Head` case. **Changed:** `cas.ErrHeadMoved`, `cas.ErrHeadTarget`,
  `remote.ErrHeadMoved` and `remote.ErrHeadTarget` are the root's
  sentinels, so one `errors.Is` matches every store; `cas.SetHead`
  refuses a leaf label with `ErrHeadTarget`. A remote `PUT …/head`
  without `durable` moves the live head only, as RFC 0003 allows, over
  every store; over `cas` it was durable whatever was asked, and the
  client's own head moves before an append ask for none. (#201, #202)
- **A root appended to a session with a head is a branch, and the head
  does not move (RFC 0002, Append; RFC 0003, Writing).** RFC 0003 had
  the server put the head to none first, so the root continued, against
  RFC 0002. A writer that wants the head on the root moves it by the
  compare-and-swap. **Changed:** an entry whose ID the caller set and
  whose parent is empty is a root: `Session.Append`, `Prepare` and every
  store no longer fill its parent from the leaf, which refused it as
  `ErrBadID`; an entry without an ID is still filled from the leaf. The
  remote server no longer resets its head before a root, and the remote
  client, whose writer continued a root by resetting its leaf, moves the
  server's head onto it after the append. (#256)

- **Security: every request to the store protocol is authorized against
  the session it names, a resumed follow included.** RFC 0003 says so
  under Following and Security considerations: an event ID, like a hash,
  is not a capability, and a refused session is answered `no_session`. A
  follow resumed from `Last-Event-ID` or `after` went straight to the
  session's shared follower without reading the store, so a program that
  authorized sessions in a store wrapper served any reader who held
  another principal's event ID. **Added: `remote.WithAuthorize`** and
  its `Authorizer`, asked on every route under `/v1/sessions/{id}`, on a
  create (and a fork's origin, and its base, which must be reachable
  through a session the caller may read), on a ref update or pushed ref
  for the session it moves to and for its current and expected targets
  (refused as `no_ref`, naming neither), on a ref's resolve, log, follow
  and listing for the session its target names (a refused ref is
  `no_ref`), for each session in a listing, and for each session an
  object is reached through. Without it a scope still covers every
  session, as before. (#221)

- **Dependencies:** `openresponses` v0.0.17, from v0.0.13, in the root
  and the `sqlite` and `otel` modules. It never takes a member the
  request type declares from `Request.Extra`, and its struct drops a
  declared member recorded empty (`"stream":false`, `"include":[]`) and
  cannot hold some values (`"metadata":{"n":1}`). So the request hash
  no longer goes through it: **Added: `Settings.RequestJSON` and
  `Context.RequestJSON`**, the rebuilt request as JSON with every
  recorded member exactly as recorded, which `Verify`, `RequestHashFor`
  and `SetRequestHash` hash, and `Continue` builds the successor's
  config from the settings directly. `Settings.Request` decodes a
  declared member such as `temperature` into its field, and errors on
  one its field cannot hold. No request hash and no fixture moves.

- **RFC 0001 defines `host` and `instance` in `env`'s `workspace`
  (0.14, unreleased).** `host` names the machine the file system is on,
  `instance` which file system among those the rest of `workspace`
  describes, as a container's ID; both are opaque strings, and `ref` is
  absent for `local`. A writer SHOULD write `host` whenever another
  machine could hold the same `kind` and `ref`, every `local` workspace
  among them, and `instance`
  whenever a restart gives a new file system. The substitution rule
  already compared every member, so no file reads differently. The
  library is unchanged: `Workspace.SetMember` still writes both, and
  the format stays 0.13 until the rest of 0.14 lands.
  (ChristopherDavenport/agentworkspace#3)

## v0.0.30 - 2026-10-26

- **Added: `remote.WithChallenge`.** A `Handler` sends the value as the
  `WWW-Authenticate` header on every 401 it writes: its authenticator's
  refusal, the refusal with no authenticator configured, and a store's
  own 401. RFC 9110 §15.5.2 requires the challenge on a 401; the package
  ships no authentication, so the program names its scheme, for example
  ``WithChallenge(`Bearer realm="dax"`)``. Without the option no
  challenge is sent, as before.

## v0.0.29 - 2026-10-25

- **Changed: `remote` ships no authentication (breaking).** The package
  says what a request may do, and the program decides who it is from:
  each route's scope, `Principal`, the `Authenticator` hook and
  `WithAuthenticator`, `PrincipalFrom`, `ErrUnauthenticated` and
  `ErrForbidden` with their `auth` and `scope` codes, and the refusal of
  every request with no authenticator (or `WithInsecureNoAuth`) are
  unchanged. Removed: `BearerTokens`, the static bearer-token
  authenticator, which a program replaces with an `Authenticator` of
  its own over the credentials it issues, returning
  `ErrUnauthenticated` for one it does not accept; and the client's
  `WithBearerToken`, which a program replaces with `WithHTTPClient` and
  a `RoundTripper` that adds its Authorization header. RFC 0003 is
  unchanged; its reference implementation section says the scheme is
  the program's.

## v0.0.28 - 2026-10-18

- **Changed: a redacted session hashes independently (RFC 0001 0.13,
  Redaction).** A redactor gives each redacted `response` the
  `request_hash` of the request the redacted session rebuilds for it,
  when the entry it was made from carried one, and none when it did
  not. It never keeps the original's. A redacted session then verifies
  like any other, and readers hold a redacted entry's `request_hash` to
  the usual rule. 0.13 as released in v0.0.27 let a redactor keep the
  original's `request_hash`; v0.0.28 no longer allows it. No released
  redactor had written one, so no 0.13 file holds a kept hash, and RFC
  0001 records the change under "Changed after writers of 0.13 were
  released". The format stays 0.13 and no hash of an existing file
  moves.
- **Changed: `agentsession verify` fails a `request_hash` mismatch in a
  0.13 redacted session.** v0.0.27 counted a mismatch on a response
  carrying `redacted` apart, as one "a redacted entry's request_hash
  may", and failed nothing over it. It is now a MISMATCH and fails, in a
  file and in a store's verify, as on a native entry, and a redacted
  session made under the new rule, resumed natively or not, verifies
  whole. Only a redacted file whose header declares a minor before
  0.13, every entry of which is the redaction's, keeps the exemption;
  its summary now reads "N redacted before 0.13 differ as expected".
  The lines saying the ids verify the redacted file and not its
  original, the `redacted_from` line and the redacted and native counts
  are unchanged.
- **Added: `Session.RequestHashFor` and `Session.SetRequestHash`.**
  `RequestHashFor(parent, r)` computes the `request_hash` the response
  `r` verifies with when appended under `parent`, the leaf when it is
  empty, through the code `Verify` rebuilds and hashes a request with,
  so the two cannot disagree; a parent the session lacks is
  `ErrNoEntry`. `SetRequestHash(r)` sets it under `r`'s own parent when
  `r` carries a `request_hash` and leaves a response that recorded none
  without one. A redactor calls it on each response it has rewritten
  and remapped, just before committing it. `RewriteStrings` still never
  gives `f` a `request_hash`; its docs, `SetRedacted`'s and `Verify`'s
  now point at `SetRequestHash`.
- **Changed: `storetest` holds redacted sessions to their request
  hashes.** The original its redacted cases build holds a response
  whose request holds the secret, the redactor recomputes its hash, and
  every response of each redacted session, as built and as the store
  holds it, must verify.

## v0.0.27 - 2026-10-17

- **Changed: the format is 0.13.** A writer raises every file it appends
  to, so a reader of 0.12 refuses those files until it is upgraded. A
  0.5 to 0.12 file reads as it stands; no hash moves.
- **Added: a redacted session names its original (RFC 0001 0.13,
  Redaction).** `Header.RedactedFrom` is the header's `redacted_from`
  member (`RedactedFrom`): the original's `Session` and the redaction's
  `Profile`. Members it does not define, the namespaced ones a
  redaction records about itself among them, a profile in another form,
  and an `entries` or `aligned` member, stay in its `Extra` and write
  back as read. A header carrying it, with `session` a non-empty
  string, on a session that is not `Redacted`, or naming the session
  itself as its original, is refused with `ErrRedactedFrom`, by
  `Header.Validate` and so by `Read` and `Scan`. The member is defined
  from 0.13: in a file that declares an earlier minor, which was free to
  hold the name in any form, it stays in `Header.Extra` and is neither
  decoded nor refused, as is one in a 0.13 file that does not decode as
  the object.
- **Added: a redacted entry says what it was made from (RFC 0001 0.13,
  Redacted entries).** The body member `redacted`, which any entry may
  carry, as `legacy_id` is, lists the positions in the original's file
  order of the entries the entry was made from: each element a position
  `n` or an inclusive range `[from, to]`, ascending and not
  overlapping, and `[]` for an entry the redaction added. `RedactedOf`
  reports whether an entry is redacted and returns its `Span`s, a
  single position having `From == To`; `SetRedacted` marks an entry,
  refusing spans not in that form with `ErrBadRedacted`, and writes a
  position as `n` and a range as `[from, to]`; `ClearRedacted` takes
  the member off. The member round-trips byte for byte through `Read`
  and `Write` and is hashed as body content. A value in another form is
  kept as written in `Unknown`, and the entry is not redacted. In a file
  that declares a minor before 0.13 the member is unknown whatever its
  form, and kept as written: `Read`, `RawEntry.Decode` and
  `Session.Extend` read each entry under the minor its file declared;
  `UnmarshalEntry`, given a line alone, reads it as this package writes
  it, and `GateEntry(format, e)` applies a header's minor to an entry
  so decoded. The cas store's log read (`ReadLog`) and the followers of
  the cas and sqlite stores apply it by the stored header, and every
  follower (memory, jsonl, cas, sqlite, and so remote) reads the session
  again, as a `Reset`, when the store raises the header, so an entry
  appended after the raise is read under the raised format. The remote
  client's path read (`Client.Path`) carries no header and decodes as
  `UnmarshalEntry` does; a caller gates it with the session's format.
  `RewriteStrings` and `RemapRefs` keep a member read that way unknown.
- **Added: a file holding `redacted_from` or `redacted` from before
  0.13 is never raised, and no 0.13 session is made over one.**
  `Session.RaiseRefused(format)` is the rule: it refuses with
  `ErrNoRaise`, an `ErrUnsupportedFormat`, to write a session at 0.13
  or later whose header holds `redacted_from` from before 0.13, or one
  of whose entries holds a `redacted` member read under such a header,
  since the format would give the member a meaning it was not written
  with. `Header.Raise`, the raise a writer makes before it appends to a
  session of an earlier minor, applies the header's half. `Read` holds
  such a file at its own format in memory, so `Write` keeps it (a file
  before 0.5 takes 0.12, since its entries are rehashed as 0.5's), and
  `Session.Extend` does the same for an entry it adds; `Session.Append`
  and `Prepare` refuse an entry to its session, and refuse an entry so
  read to any session until the writer clears it (`ClearRedacted`) or
  marks it (`SetRedacted`). `Fork` refuses a fork at 0.13 or later whose
  prefix holds such an entry, and a fork written under a minor before
  0.13 whose prefix holds a redacted entry. The memory, jsonl, cas and
  sqlite stores raise the header on an append after their session's
  `Prepare`, so an entry's member stops an append's raise too; the
  memory store now raises at all. cas refuses an exchange that would
  raise a header holding `redacted_from` before anything lands. A store
  that raises a header outside an append, as an exchange or a fork's
  create does, is to call `RaiseRefused` on the session it holds. The
  conformance suite
  (`storetest`) gains the header case, an entry case (with the new
  `Options.Lower`, which a store that can rewrite a stored header's
  format provides) and a follow across a raise, which every store runs.
- **Changed: the context hash leaves `redacted` out,** in whatever form,
  as it leaves `legacy_id` and `normalised`, since RFC 0002 counts it as
  provenance. No context hash of a session without the member moves.
- **Added: `RedactedSessionID`,** the ID RFC 0001 recommends for a
  redacted session whose redaction writes a profile: a UUIDv5 under the
  nil namespace over the canonical JSON array
  `["redacted","<original>","<profile>"]`, so one original under one
  profile has one redacted session, whose ID stays as it grows and
  which a redaction repeated over a store finds again, and an ID holding
  a slash cannot make two names one.
- **Added: `RemapRefs` and `RemapHeaderRefs`, for a writer that
  re-points a session's references (#236).** `RemapRefs` re-points every
  member of an entry that names an entry or a session through a `Remap`
  of two callbacks, `Entry(session, entry)` and `Session(id)`, and
  returns a new entry (`Remapped.Entry`) with the references a callback
  left as written (`Unmapped`, each a `Reference` with its JSON
  Pointer) and whether it was an extension entry, whose own members it
  cannot read (`Opaque`). The members are parent, parents, an item's
  queued_from, a compaction's first_kept and its checkpoint's omit
  items, a branch summary's from, the target of a label, an outcome, a
  dispatch, a decision, a judged_by link and a cancel notice, a config
  entry's omit items and the of of an omitted part that is a keep, and
  a link's session. Each is taken only where the format defines it: an
  of beside an id, or one of those names in another form, is body text.
  Kept extras stay beside the member they were beside, re-pointed
  parents are sorted as a writer writes them, an extension entry's as a
  core entry's, and an entry whose fields did not write its line back
  is written as that line with the references changed.
  An entry's `redacted` names entries of the original by position, not
  by id, and is left as it was. `RemapHeaderRefs` re-points base and
  parent_session, and leaves redacted_from.
- **Added: `RewriteStrings` and `Rewriter`, for a writer that rewrites
  a session's bodies (#236).** `RewriteStrings` applies a deterministic
  function to every string of an entry's body: typed members, Unknown,
  the extras a reader keeps beside a typed member, an extension entry's
  members, items and inline media, and a normalised record's `was`,
  rewritten as the JSON text it is or, for a number, as its digits, and
  `raw`, decoded and encoded again, so the original value does not
  survive in the record; and the paths an env entry's `files` are keyed
  by, the one place the format keeps data in member names, two paths
  made one being refused with `ErrKeyCollision`. Never another member
  name (a tool name, an extra key, a key inside custom data), the
  envelope, legacy_id, `redacted` in any form, a reference, a hash (`request_hash`, an
  instruction part's `hash`, an env entry's file hashes), a sidecar
  URL, or a `call_id` where the format defines one (an item, a
  dispatch, a decision, a link, a custom entry, a run end's pending
  list): it pairs entries and derives subsession IDs, so a redactor
  that must change one changes them all itself. A `call_id` inside data
  the format does not define is text. The function is called in one
  order: members sorted, elements in index order. Instructions that are
  the join of their parts are rebuilt from the rewritten parts rather
  than rewritten whole, so a rewrite cannot cross a part boundary; a
  `Rewriter` (`NewRewriter`), one per session file given its entries in
  file order and not safe for concurrent use, resolves parts named by
  hash or keep as context building does and gives a part named by hash
  the hash of the rewritten text. Instructions beside a part it cannot
  resolve are refused with `ErrInstructionsJoin` when the function would
  change them. The result never writes the line its input was read
  with.
- **Changed: migration from before 0.5 rewrites every entry-naming
  member.** It runs on `RemapRefs`, so omit items, an omitted keep's of
  and a judged_by link's target in such a file are rewritten too, and
  one that names no earlier entry leaves the session unresolved, as RFC
  0001's versioning section asks. An of where the format does not
  define it, beside an id, is left as written, as before. No fixture
  moves.
- **Changed: stores hold redacted sessions as any other (RFC 0002,
  Redacted sessions, #233).** A redacted session is created, appended
  to with redacted entries as its original grows, resumed with native
  entries, imported and exchanged, grown since or not, in every store;
  `Continue` continues one. cas `Import` no longer refuses a redacted
  projection: it verifies every line and holds it. Every store's
  `Create` refuses a header whose `redacted_from` RFC 0001 calls
  malformed (`ErrRedactedFrom`): on a session that is not redacted,
  naming no session, or naming the session itself, typed or held in
  `Extra` as a header decoded without a format holds it, which the store
  would otherwise have written as a file `Read` refuses; remote answers
  it `bad_entry`. `CheckCreate` is that refusal, for a store elsewhere.
- **Added: an import for every store (`Importer`).** The memory, jsonl
  and sqlite stores gain `Import(ctx, r, asRecord)`, cas's signature,
  and the root package names it as an optional interface. Each follows
  RFC 0002's import: every line verifies; a session ID the store holds
  (`ErrSessionExists`), a `redacted_from` without `redacted` or naming
  the session itself (`ErrRedactedFrom`), an own entry above the base
  (`ErrBaseRule`), and a fork whose media differs from that of the held
  session whose own entries include the base (`ErrMediaDiffers`, which
  every store's create of a fork, `Fork` and cas's exchange return too,
  and remote answers as `bad_base` with that reason), found by
  following `parent_session` up to it as cas does, are refused; a cut
  last line is a `*TruncatedLine`. What it imports is committed before
  it returns, and a refused jsonl import or create leaves no project
  directory behind, while a create racing another's refusal makes the
  directory again rather than fail. Those three keep a session's head only in its entries and no
  record mark: they refuse a file whose head only a projection's
  synthetic leaf marker names (`ErrSyntheticMarker`), where cas discards
  the marker and keeps the head, and do not read `asRecord`.
  `ReadForImport` and `CheckImportMedia` are the checks, for a store
  elsewhere.
- **Changed: a header that arrives by push or fetch is validated, and
  its entries read under it.** cas runs `Header.Validate` on it as
  import does, so a `redacted_from` without `redacted`, or naming the
  session itself, is refused before anything lands, and `Receive` reads
  the closure's entries under the header's format (`GateEntry`), so one
  decoded under another carries no redacted member the header's minor
  does not define. remote validates a pushed header before it looks for
  any object: a header RFC 0001 calls malformed is `bad_entry`, with the
  reason `redacted_from` for that member's rule, which matches
  `ErrRedactedFrom` on the client.
- **Changed: no store writes a redacted member under another minor.**
  cas's exchange asks the held session's `RaiseRefused` before it
  raises the header to a pushed or fetched format, so a 0.12 session
  one of whose entries holds `redacted` is not raised by an exchange.
  Every store refuses a fork at 0.13 whose prefix holds such an entry
  (`ErrNoRaise`) and a fork written under a minor before 0.13 whose
  prefix holds a redacted entry (`ErrUnsupportedFormat`): the memory,
  jsonl and sqlite stores create through `Fork`, and cas asks `Fork` of
  the session that holds the base, its owner or, when no session owns
  it, one that holds it on its prefix, read under its own header,
  whenever that header or the fork's names a minor before 0.13, and
  refuses when it cannot read it.
- **Added: a store set to hold only redacted entries.** The store a
  publisher pushes to, which fails closed: it refuses, with
  `ErrNotRedacted`, a session whose header does not carry `redacted`,
  by create, import, push or fetch, and every entry that carries no
  `redacted` member, by append, import, push or fetch, a prefix entry
  included: a fork's own entries and a resumed redacted session's
  native entries alike. `CheckRedacted` is the check, for a store
  elsewhere. `cas.WithRedactedOnly` records the setting in the store's
  layout file, so every later open obeys it, with the option or
  without, every create, import, append and exchange reads it again,
  so a store opened before it was set obeys it too, and a release that
  does not know it refuses the store with `ErrLayout`; the open that
  sets it refuses a store that already holds a session or an entry
  that is not redacted, and nothing unsets it. A layout file is never
  written over one that is there, so an open racing the setting cannot
  erase it, and what another process's setting refuses after a first
  check leaves no object behind. A writer of an earlier release that
  already has the store open never reads the setting: stop every one
  before setting it. Over RFC 0003 a refused push leaves the objects it
  uploaded in the server's store, named by no session, until a sweep
  (#244). `jsonl.WithRedactedOnly`, `sqlite.WithRedactedOnly` and
  `MemoryRedactedOnly`, which `NewMemoryStore` now takes as a
  `MemoryOption`, set the process's store only; the jsonl and sqlite
  ones refuse to open over a root or database that already holds a
  session or an entry that is not redacted. A memory store hands out its
  own sessions, and an entry added through one bypasses the store, so
  a store that must fail closed is cas. Turning cas's setting on scans
  every session under the sweep's lock, and a cas store not set this
  way reads its layout file at each create, import, exchange and append.
  A remote client given
  `remote.WithRedactedOnly` refuses, before it sends anything, to
  create a session without `redacted`, to append or write an entry
  without it, and to push a session holding either.
- **Added: `Original` and `Redactions`.** `Original(ctx, store, s)`
  reads the original a redacted session names in `redacted_from` from
  the store, `ErrNoSession` when it lacks it, and maps each redacted
  entry to the original's entries its positions name, ranges expanded,
  over the original's file order; a native entry and an added one (`[]`)
  map to nothing, and a position past the original the store holds is
  `ErrStaleOriginal`, which a fetch may cure. A fork's prefix, another
  session's own entries, is mapped in the original that session names,
  following `parent_session`, where the store holds it. `Redactions(ctx,
  store, id)` lists the sessions the store holds whose `redacted_from`
  names `id`, from `List`. `FileOrder` is the order positions count in,
  RFC 0002's projection order: the prefix root first, then the own
  entries.
- **Added: remote carries RFC 0003's `not_redacted` (403),** which
  matches `ErrNotRedacted` on the client (`CodeNotRedacted`). The server
  has no import; a session reaches it by create and append, or push.
- **Added: `storetest` runs import and the redacted cases on every
  store:** an import held in file order, a fork included, and its
  refusals, the media of a fork naming a fork that holds the base on its
  prefix, and a projection with a synthetic marker; a redacted session
  created and grown, resumed natively, imported and grown, and pushed
  again grown; a redacted-only store refusing an original, a fork and
  a native entry by create, append, import and push, an entry whose
  redacted member is from before 0.13 or malformed, and taking a grown
  redacted session; a create with a malformed `redacted_from` refused; `Original` over positions, a fork's prefix
  included and two hops up `parent_session`, and an ancestor's original
  held short; `Redactions`; and a fork over an old redacted member, held
  owned or only on a prefix, and one under 0.12 over a redacted prefix,
  refused. The suite imports through a store's `Importer`;
  `Options.Import` is for a store whose import is not one, a remote
  client over a store that has one, and `Options.Push` and
  `RedactedOnly` give it the other paths. Every store here gives
  `Options.Lower`, the memory store by importing the session, its
  header lowered, into a store of its own.
- **Fixed: `agentsession verify` of a redacted file (#234).** It
  reported every `request_hash` as a MISMATCH and said each id was
  checked as if against the original. Now it says the ids verify the
  redacted file and not its original, prints `redacted_from` (the
  original's session, the profile, and the names of its other members),
  or that a 0.12 redacted file names no original, and counts the
  entries a redaction made and those appended natively ("9 redacted
  entries, 2 native"). A `request_hash` that no longer matches on a
  response carrying `redacted` is counted apart, as expected, and fails
  nothing, in a store's verify too; on a native response it fails, as
  in any session. A redacted file before 0.13 marks no entry and took
  no appends, so every entry of one counts as redacted. A line whose id
  does not verify still fails. `show` prints the link in a `redacted
  from` row.
- **Added: ATIF from a redacted session says what the redaction made
  (#235).** The root `extra.agentsession` of a document `ToATIF` builds
  from a redacted session carries `redacted: true` and `redacted_from`,
  the header's object with every member it holds, extras included. A
  step made from a redacted entry carries that entry's `redacted` under
  `extra.agentsession.redacted`, as the entry writes it; a step made
  from several entries, an agent step from its items, its response and
  the outputs observed in it, also carries `redacted_entries`, an
  object from each redacted entry's ID to its `redacted`. A step from
  native entries carries neither. Nothing in `export` checks a
  `request_hash`, so a redacted session exports, through
  `Trajectories`, `ToATIF`, `Items` and the CLI's `export`, like any
  other.

## v0.0.26 - 2026-10-15

- **Fixed: the jsonl store keeps every session file under its root.**
  `jsonl.Store.Create` built a file name from the header's `id` and
  `cwd` without checking either, so a header from a remote client or an
  imported file could write outside the store: an ID holding `../`, or
  a working directory of `/..`, whose project key was `..`. Create now
  refuses an ID outside the cas store's rule (letters, digits, `.`,
  `_` and `-`, at most 200, not `.` or `..`) with the new
  `jsonl.ErrBadName`, `ProjectKey` maps a key of `.` or `..` to
  `default`, and Create checks the path it is about to write lies under
  the root. Sessions already in a store are found as before.

## v0.0.25 - 2026-10-13

- **Fixed: the SQLite store holds an append to the writer's rules.**
  `sqlite.Store.Append` committed the entry without
  `Session.Prepare`, so it took what every other store refuses with
  `ErrCalleeLink`: a peer link that names no call, and a cancel notice
  whose target is not a callee link of its call on its path. It now
  prepares the entry first, and stores nothing of one it refuses. The
  conformance suite (`storetest`) gains the case, which every store
  runs.

## v0.0.24 - 2026-10-11

- **Changed: the format is 0.12.** A writer raises every file it appends
  to, so a reader of 0.11 refuses those files until it is upgraded. A
  0.5 to 0.11 file reads as it stands; no hash moves.
- **Added: callees in another system, and the `peer` relation (RFC 0001
  0.12, `link`).** The link that names a call's callee follows the
  callee's lifetime: one the call started, whose work the caller ends or
  asks to stop when it gives the call up, is a `subsession` wherever it
  runs, and one whose work outlives the call and keeps its own record is
  a `peer` (`RelPeer`). A link naming a callee reached over a protocol
  such as A2A carries `url` (the endpoint called, never a name the
  callee claims), `task` (absent when the callee answered with a
  message) and `context`, and `session` only when the callee publishes
  one (`LinkEntry.URL`, `Task`, `Context`; `Callee`, `NewPeerLink`,
  `NewCalleeSubsessionLink`). A call dispatched again gets a link for
  each callee it reached. A caller that tells such a callee it no longer
  wants the work records a cancel notice, a later link of the call with
  `cancel: "sent"` and a `target` naming the callee's link
  (`CancelSent`, `NewCancelSentLink`): that it asked, not that the work
  stopped. `Callees` reads a path's callee links in order, each with the
  dispatch it belongs to, whether a notice named it (`Cancelled`) and
  whether the call's output came from it (`Answered`: the output
  follows its call's last dispatch, no notice names it, no `answer`
  decision between).
- `Append` and `Prepare` refuse a new peer link with no call or neither
  a url nor a session, and a cancel notice whose target is not a callee
  link of its call and relation on its path (`ErrCalleeLink`); `Commit`
  and `Extend`, which read paths use, do not. The decoder takes each new
  member only where the format defines it (task and context beside a
  url, cancel beside a target), so a stored link is never refused on
  read, and `VerifyRecords` reports a stored link that carries a 0.12
  member and breaks its rules. Its rules, and `VerifyLinks`' skipping a
  callee in another system or a cancel notice, turn on the members a
  link carries, not the file's header, so a raised file verifies as it
  did. Migration rewrites a cancel notice's target. The ATIF export lists callees in another system and cancel
  notices under the root's links rather than embedding them; `describe`
  shows url, task, context and cancel.
- **Changed (otel): links annotate the call's tool span.** A link after
  the call's hand-off is an event on the span it opened, not a pending
  decision that opened a second span at the record's end; a cancel
  notice is a `cancel` event (`EventCancel`). Link events carry
  `agentsession.link.url`, `.task`, `.context` and, on a notice,
  `.target`; a peer sets `agentsession.peer` on the span (its url, or
  its session when linked by that alone), and a callee with no session
  sets no empty `agentsession.subsession`.
- Added: the `peer.jsonl` conformance fixture.

## v0.0.23 - 2026-10-11

- **Added: the rest of `remote`'s reads (closes #213).** The log read
  (`GET …/log?after=&durable=`), over a store that keeps a log of
  records (`cas`; capability `log`): each append or head move with its
  seq, the head after it, its outcome, whether it is committed and a
  cursor a follow resumes from, a stale cursor answered with the whole
  log and `reset`. `durable=true` on the log and the follow (capability
  `committed_view`): only committed records, the server committing a
  session it holds the writer of first; a commit answers its cursor.
  `contents=since-fold` on a path (capability `shallow`, every store).
  A ref's follow (`?view=follow`, capability `ref_follow`, `WithRefPoll`).
  A bound on a follow's snapshot (`WithSnapshotLimit`, 64 MiB by
  default, published as `snapshot_bytes`): past it a `cas` server sends
  the remaining records without their lines, and another refuses with
  the new `too_large` (`ErrTooLarge`). The client adds `Log`, `Path`
  (every envelope and content verified; `Lacks` names a shallow path's
  missing contents), `FollowCommitted`, `FollowRef`, `remote.Fetch` (a
  session read from the server's committed log and objects into a local
  `cas` store) and `remote.TakeBack` (fetch, hand the server's record
  over at that head, declare the local store the record), and reads a
  snapshot's line-less records as objects.
- Added: `cas.Store.ReadLog` (a session's log records after a cursor,
  each with the follower's own cursor and whether it was committed; a
  durable read commits a session the store holds and stops at the
  committed view), `cas.Store.LogCursor`, and `cas.ReceiveOptions.Fetch`
  (admit a closure as Fetch does).
- Fixed: `cas`'s follower held back the records of a log line until all
  of its appends' objects were there; before, the records ahead of the
  missing one were yielded with the line's cursor, so a follower that
  resumed there skipped the rest of the line.
- RFC 0003, the remaining reads: the log read is a capability (`log`);
  a head move's `seq` is the entries before it; records a follower does
  not see move the cursor without a line; a log cursor and a follow
  event's ID are one; a stale cursor is answered with the whole log and
  `reset`; the end frame carries the cursor and head; `durable` on a
  plain follow and the `committed` event are a capability of their own
  (`durable_marks`), which the reference server does not offer; past
  `snapshot_bytes` a server with objects sends records without lines and
  one without refuses with `too_large` (413); a ref absent when its
  follow starts is `no_ref`, and one set to none is a null target with
  no state; a garbled sentence on an empty path is mended; and the
  reference implementation's fourth slice, and what it leaves.
- **Added: `remote` writes, under leases (part of #213).** The handler
  serves create (`POST /v1/sessions`, leased from its first instant
  with `lease_ttl_ms`), leases (acquire, renew, release, and an admin's
  break), append (`POST …/entries`, NDJSON lines, stopping at the first
  refusal, with each entry's outcome, durable and unresolved fields, the
  head after the batch, and `Idempotency-Key`), the head's
  compare-and-swap, commit where the store has one (`cas`'s `Sync` and
  `SetHead`), delete, and ref updates (`PUT /v1/refs/…`). Every write to
  a session carries its lease's fencing token (`Lease-Token`), and one
  whose lease is not the current one is `lease_lost`. Scopes `write`,
  `refs` and `admin` join `read` (`AllScopes`); `WithLeaseLimits` sets a
  lease's default and longest time. The client is now the library's
  `Store` and `Writer`: `Create` and `Open` take a lease it renews until
  `Release`, `Delete` or `Close` (`WithHolder`, `WithLeaseTTL`); an
  append is prepared on the client's own session and sent as a complete
  line, and a leaf the writer moved moves the server's head first, by
  compare-and-swap; `UpdateRef` is the ref's compare-and-swap, a lost one
  a `RefMovedError`. The library's store suite now runs through the
  client, writes included, on the memory, JSONL and cas stores. New
  errors: `ErrLeaseLost`, `ErrHeadMoved`, `ErrHeadTarget`, `ErrMirror`,
  `ErrSynthetic`, `ErrBadEntry`, and the RFC's write-side codes; a
  problem's `reason` matches the library rule's sentinel too.
- **Added: `remote` exchange (part of #213).** Over a store with object
  spaces and marks (`cas`) the handler serves objects (`GET`/`HEAD`/`PUT
  /v1/objects/{space}/{hash}`, checked against the hash, `private`
  and immutable; `POST /v1/objects/missing`, the negotiation, per
  caller), push (`POST …/push`: the closure by hash, admitted as RFC
  0002's exchange, the head by compare-and-swap, the refs carried, a
  handover with `mark: "record"`), declare-record (`POST …/record`, a
  compare-and-swap on the head) and handover to a client (`POST
  …/handover`, under the lease). An object is served, and reported held,
  only to a caller a session reaches it for, or that uploaded it;
  `WithUploadGrace` sets how long an upload is kept for its uploader
  (published as `upload_grace_ms`). A session's state carries its mark,
  and a mirror is not leased (`mirror`). Scope `exchange` joins the
  others. The client reads objects through a cache keyed by hash
  (`Object`), and has `Missing`, `PutObject`, `DeclareRecord`,
  `HandOver` and `SessionInfo.Mark`; `remote.Push` is the local-first
  writer's helper, a push from a local `cas` store that reports what
  `cas.Store.Push` between two stores reports. New errors and codes:
  `no_object`, `bad_object`, `missing_object` (`ErrMissingObject`, the
  problem's `Missing`), `header_differs`, `not_record`, `bad_ref_target`
  (`ErrBadRefTarget`); a failed handover's problem carries what the push
  did as `Push`.
- Added: `cas` for an exchange across a wire: `Object`, `HasObject` and
  `PutObject` in RFC 0003's spaces (`SpaceEntries`, `SpaceContents`,
  `SpaceMedia`; `ErrNoObject`, `ErrBadObject`), `SplitEntry`,
  `JoinLine`, `ContentOf`, `BlobsNamedBy`, `Closure` (a session's closure
  as a push sends it) and `Receive` (a push admitted, as Push's receiver
  does), `MarkOf` (the mark and head from the committed log, without
  holding the session), `Head`, `DeclareRecordAt` and `HandOver` (mark
  changes as compare-and-swaps on the head).
- Changed: `cas`'s exchange refuses an own entry that hangs from neither
  the base nor an own entry with `agentsession.ErrBaseRule`, and a head
  on a leaf label with the new `ErrHeadTarget`, where it returned plain
  errors.
- Added: `Writer`, a store that reports what an append did (`Write`,
  with its `Result`). The cas store and the remote client implement it.
- Changed: `remote.Client.UpdateRef` writes, where it was refused with
  `ErrReadOnly`; `Problem.Unwrap` returns the code's sentinel and the
  reason's.
- RFC 0003: a lease's acquire returns the head it starts from and its
  token as a decimal string; create's lease takes its holder from the
  `holder` query parameter, and a retry while that lease holds is
  `session_locked`; an append's response gives the head after the
  batch, and a batch refused at its first line is that line's problem;
  a complete line's null parent is a root, and an incomplete line is
  filled as a store fills an entry; a head is not moved to none; the
  problem members `reason`, `head`, `holder` and `target`; and the
  reference implementation's slices, its tokens and its one mechanism.
- RFC 0003, exchange: hashes on the object routes are `sha256:` and the
  hex digest, a media blob's its sidecar URL's; an upload is reachable by
  its uploader, who may push it and is told it holds it, for
  `upload_grace_ms`; `missing` needs exchange scope; `missing_object`
  carries the hashes as `missing`; a failed handover's 409 carries the
  push's response as `push`; declare-record needs no lease (a mirror
  cannot be leased) and exchange scope, and answers `{mark, head}`; the
  handover route is listed under Writing, needs write scope and the
  lease, and ends the lease; and the reference implementation's third
  slice.

## v0.0.22 - 2026-10-10

- **Added: package `remote`, RFC 0003's read side over HTTP (#211).**
  `NewHandler` serves any store the library offers: `GET /v1/` says
  what it supports, and the session listing, a session's state, its
  path, following and refs' resolve, listing and log are served; the
  rest of the protocol answers 501 `unsupported`. Errors are RFC 9457
  problems with the RFC's codes, and every response about a session
  carries its incarnation. Following is server-sent events from one
  follower per session that every client shares, which keeps the
  recent events, so a client that resumes from one is served without a
  load, and cuts a client that falls behind with `overflow`. Requests
  are authenticated (`WithAuthenticator`, `BearerTokens`, a `read`
  scope; `WithInsecureNoAuth` for tests), and with no authenticator the
  handler refuses everything. `Dial` returns a `Client` that implements
  `Reader`, `Follower` and `RefStore` (reads; `UpdateRef` is refused
  with `ErrReadOnly`), verifies every entry by its hash before it yields
  it, treats a stream cut before its terminal frame as an error, and
  resumes by itself from an `overflow`. The library's conformance suite
  passes over it on the memory, JSONL and cas stores.
- RFC 0003: the extra filter's name and value split at the first colon
  after which the rest is JSON (names are namespaced with colons); a
  snapshot's records carry `seq`, `entry` and `line`, with the head
  given once; a server without a committed view omits `durable`; the
  `overflow` code; an empty path's state goes in its `end` frame; a
  ref's incarnation is sent when the store reports it; the reference
  implementation is a package of the root module, and its first slice
  is described.

## v0.0.21 - 2026-10-02

- **Fixed: the memory store keeps a copy of each entry appended through
  it.** It held the caller's entry, so a caller writing to it afterwards,
  as agentturn's recorder sets the ID it was given, changed what the
  store held, raced with a `Follow` reading it, and could leave an entry
  whose ID no longer matched its hash. The caller's entry is still
  filled, its parent, time and ID, as before.
- **Fixed: the `jsonl` store's takeover of a stale lock was not atomic,
  so two processes could hold one session.** A lock left by a process
  that no longer runs is taken over by reading its holder, removing the
  file and creating a new one; with two takers, one that had read the
  stale lock could remove the fresh one the other had just created, and
  both then held the session and appended to it. The takers of a
  directory's locks now take turns through an flock on
  `.agentsession-guard` in it, held for that decision alone and dropped
  by the kernel with its process, so what a taker removes is the lock it
  read. The refs file's lock is taken the same way. On a platform
  without flock, and on a file system that reports none (ENOTSUP,
  ENOLCK), the takeover is as it was, with its race, and the store
  stays usable.
- **Refs: names that point to sessions, moved by compare-and-swap.** A
  harness names its conversations by a channel, a ticket or a user, and
  the store had nowhere to keep the name, so each harness kept a map
  beside it and two harnesses on one root raced on it. `RefStore` is the
  new interface: `ResolveRef`, `UpdateRef(name, expected, next, reason)`,
  `ListRefs(prefix)` and `RefLog(name)`. A ref is a slash-separated name
  and a `RefTarget`, a session ID and optionally an entry of it that the
  ref pins. `UpdateRef` is the only write, a compare-and-swap with none
  as an expected value (create if absent) and as a next one (delete); a
  stale expected value fails with `ErrRefMoved`, whose `RefMovedError`
  carries the target the ref holds. A next target must be a session the
  store holds and an entry of it. A ref outlives its session: resolving
  it reports `ErrNoSession` with the target still returned, and so it
  does when another session was created under the ID since, which each
  store tells by the hash of the session's header (`HeaderIdent`) it
  recorded when the ref was set. Setting a dangling ref to its own
  target is refused; adopting the session now there is a delete and a
  create. A compare-and-swap is by value, so a ref moved away and back
  is not told apart by a caller holding the old expected value. Names are
  checked by `ValidRefName` and, against the refs a store holds, by
  `RefConflict`: no ref under a ref, and none differing only in case
  from another; no segment ends in a dot or is a Windows device name. Every update is logged, with its time and a reason, and
  the log outlives the ref. The memory, `cas`, `sqlite` and `jsonl`
  stores implement it, and the `storetest` suite gains the `Refs` cases,
  among them the races. `SessionFor(ctx, store, name, header)` is #129's
  answer: it returns the session a ref points to and creates one by
  compare-and-swap when there is none, so two callers racing both create
  and the loser opens the winner's session and deletes its own.
  `ContinueRef` continues the session a ref names and moves the ref to
  the successor; `ResolveCurrent` follows `continued_in` from a ref's
  target and says it did, leaving `ResolveRef` literal. In `cas` a ref
  is `refs/<name>` and its log `logs/refs/<name>`, in the checksummed
  record form of a session's log, names written with `%` for `/`; an
  update holds a lock for the ref, writes its record ahead and renames
  the file, and a crash between the two is finished by the next update,
  a read seeing the recorded target at once; `Sweep` keeps the entry a
  ref pins. In `sqlite` the tables are `refs` and `ref_log`, an update
  one immediate transaction, and an existing database gains them at its
  first open. In `jsonl` they are `refs.json` and `refs.log` under
  `refs.json.lock`. A `cas` exchange carries refs: `PushOptions.Refs`
  and the new `refs` argument of `Fetch` name refs that point at the
  session exchanged, and the receiver moves each by compare-and-swap
  after the closure and the head, refusing one whose expected value is
  stale with the holder reported in `Exchange.Refs` and keeping the
  closure. `agentsession refs <root> [prefix]` lists them, `agentsession
  ref <root> <name> [-log]` prints one and its log, and a command that
  takes a session in a cas store takes `ref:<name>`. RFC 0002 gets a
  *Refs* section after *Head* and a paragraph in *Exchange between
  stores*; RFC 0001 does not change. The plan is `docs/plans/refs.md`.
  **Breaking, before v1.0.0:** `cas.Store.Fetch` gained a variadic
  parameter, `Fetch(ctx, from, id, refs ...RefPush)`. A call compiles as
  before, but the function's type changed, so a method value or an
  interface that names the old signature no longer matches.
  (#129)
- **`Follow`: receive a session's entries as the store accepts them.**
  `Follower` is a new interface beside `Reader`: `Follow(ctx, id,
  from)` yields a `Snapshot` of the session, then an `Appended` change
  for each entry in the order the store accepted it, on every branch, a
  `Head` change when the store records a head, and a `Reset` when the log
  was replaced and the session is read again. It takes no hold and
  writes nothing, recovery included, so a store opened read-only can
  follow a session its writer holds. Each change carries the follower's
  own session, extended in place, and a `Cursor` to resume from; a
  cursor the log no longer holds is answered with a `Reset`. The
  iterator ends without an error when its context is done, with
  `ErrNoSession` when the session is deleted, and a session created again
  under the same ID is never continued into. The memory, `jsonl`, `cas`
  and `sqlite` stores implement it; `WithFollowInterval` sets how often
  a follower looks at a session no writer in its own process rang for,
  100 ms by default, backing off to a second while nothing changes. A
  follower of a session the same store writes is woken by the append. The
  `jsonl` store tails by byte offset and resets when the first append to
  an older minor rewrites the file, on a shrink and on a new inode; `cas`
  tails the log and resets when a recovery, `Repair`, a migration or the
  cut after a failed append replaces or shortens it, and goes through
  `Pack` and `Sweep`, which move objects and not logs; `sqlite` selects
  the rows above its last seq and resets when the seq goes backwards.
  The `storetest` suite gains the `Follow` cases and an `Options.ReadOnly`
  for a second, read-only store on the same storage. `agentsession show
  -f` prints a session and then each entry as it lands. RFC 0002 says in
  *Following a log*, under *Ordering*, what a tailing reader may assume
  of a log: whole records only, append-only but for the named
  replacements, and the visible order rather than the durable one. The
  plan is `docs/plans/follow.md`.
- **`Session.Extend` adds an entry a store already holds and places the
  leaf as `Read` would.** With no leaf label in force the leaf is the
  newest entry; under one, the newest entry descending from the mark
  that was appended after it. `Commit` applies the live rule instead,
  under which an entry whose parent is not the leaf is a branch and
  moves nothing, so a session kept up to date with `Commit` keeps the
  old tip after a writer's `Session.Branch`, which writes nothing, and
  disagrees with a `Read` of the same lines. Followers of the memory,
  `jsonl` and `sqlite` stores use `Extend`; `cas`, whose `Read` takes the
  leaf from the head records it logs, follows those.

## v0.0.20 - 2026-10-02

- **Dependencies:** `openresponses` v0.0.13, from v0.0.12, in the root
  and the `sqlite` and `otel` modules. Nothing here uses what it adds.
- **Format 0.11.** `Format` is `agentsession/0.11` and `FormatMinor` is
  11: a writer raises every file it appends to, so a reader of 0.10
  refuses those files until it is upgraded, and readers of 0.11 ship
  before writers do. RFC 0001 is draft 0.11 and says each change first,
  under *Changes since 0.10*, with its conformance fixtures; the plan is
  `docs/plans/format-0.11.md`. A reader of 0.11 reads a 0.5 to 0.10 file
  as it stands. No entry hash moves. (#178)
- **A run written `resume` over a segment that holds nothing verifies.**
  A resume refused by a subscriber to the run's start, or killed before
  it took anything up, left a segment that computes `input`, and
  `VerifyRecords` failed it and every leaf below it for ever;
  v0.0.19 answered with `Run.Empty` and a note. 0.11 accepts it as
  written, in a file of any minor, 0.9 and 0.10 included; a resume that
  adds a message or an output and takes nothing up is still reported.
  `agentsession verify` drops the note, and the `empty-resume` and
  `bad-resume` fixtures hold the two cases. (#172)
- **`InstructionsDelta` names a part out of force by hash.** A part the
  path gave its id that text and source, in force or since left, is
  named by its `hash` alone, and only a part the path never had carries
  its text; a replace and a compaction's checkpoint start the history
  afresh. A part in force with its text and another source, and one the
  path could not resolve, still carry their text, since a hash resolves
  against the part in force first. A hand-back to an agent whose parts
  another agent replaced no
  longer repeats them: the letta-memory probe's parts went from 40,620
  bytes to about 14,070. The `handback` fixture, a, b, a, holds it.
  (#173)
- **A keep in `instructions_omitted` may carry `of`**, the id of an
  earlier `config` entry, and count over the list that entry put in
  force, as resolved there. `{"keep":474,"of":"sha256:…"}` is the whole
  hand-back where the list was 37 KB. Each list a delta counts over has
  a cursor of its own; an `of` naming no entry the path holds since the
  last replace or checkpoint is kept as written, and `bad-handback`
  and `bad-handback-folded` hold it, and `verify` notes such an element without failing the
  file, through `UnresolvedOf`, which finds the config entries that
  carry one. `OmittedDelta` writes the shortest of the whole list, the
  keeps over the list in force and the keeps over each of the sixteen
  lists before it, and `OmittedPart.Of` is the member. (#173)
- **`omit` on a `config` entry records the items a request leaves
  out.** `Omit{Reasoning: OmitOtherModels}` leaves out each reasoning
  item of a response written while another model was in force, so a
  model switch under reasoning no longer leaves every later response
  unhashed; `Items` lists entries whose items contribute nothing. A delta
  sets the rule it names, adds its items to those in force and `{}`
  clears both; a checkpoint carries it. `Context.OmittedItems` says
  which entries a request leaves out and why, `Verify` reports a hash
  over the request with them in as `ErrOmitDivergence` under
  `ErrHashMismatch`, `Settings.OmitDelta` gives a recorder the member
  that takes the omit in force to the one it wants, the ATIF export lists
  such an item under `omitted` and `Items` leaves it out, and `show` and
  `verify` say so. The rule reads the model in force at the reasoning
  item's entry and never a response entry's `model`, and an empty model
  name attributes nothing: an item written under none is never left
  out, and a request under none leaves nothing out. A reasoning value
  the format does not define leaves the rule in force, and a writer
  writes no empty id in `items`. `Continue` carries
  the omit into the successor, as a checkpoint does. The `omit`,
  `omit-absent`, `bad-omit` and `omit-folded` fixtures hold the session
  as 0.11 and 0.10 write it, a divergence, and an omit carried through
  a fold. (#56)
- **A `judged_by` link relation names a session's judge.** The judged
  session records the judge's session, with an optional `target` naming
  the entry judged, the entry the judge's `outcome` names; a header's
  `parent_session` cannot tell a judge from a subagent or a fork.
  `NewJudgedByLink`, `Judges` and `LinkEntry.Target` are the API, the
  ATIF export lists one under the root's `links` with its target, and
  `ListFilter.ParentSession` is unchanged and says why. The `judged`
  fixture holds it. (#145)
- **A prefix call's dispatches are read through its origin.** A fork
  made at a call holds the call in its prefix and none of its
  dispatches, which the origin wrote off the path to the base, so every
  reader saw an unknown call with no dispatch while the store held one.
  `OriginDispatches(ctx, reader, session, callEntry)` returns the
  dispatches and the session holding them, walking the chain of forks
  through `parent_session` with the `Reader` the caller passes, up to
  `MaxOriginDepth`, and refuses a chain that does not end with
  `ErrOriginChain`; an origin the reader lacks reads as the fork alone.
  `agentsession show` on a cas fork lists the pending calls at the leaf
  with the dispatch and key it finds. RFC 0001 says where a prefix
  call's dispatches are and how a reader resolves them. (#185)
- **Read and Scan hold a file to the base rule Append enforces.** A
  file whose header names a base has one prefix, the path to the base,
  and every own entry hangs from the base or from one another; both
  readers took a file with a second root, an own entry hung from the
  prefix above the base, or lines before the base that are not the path
  to it, which Append could not then continue. One helper now holds
  Read, Scan and Append to the rule, under `ErrBaseRule`, which is
  `ErrNoEntry` too under `errors.Is`, so a caller testing for what
  Append returned keeps working; `NewBaseRuleError(detail)` makes one for
  a store that meets the rule first. Three negative fixtures cover it.
  (#161)
- **`Call.Args` passes over an answer's `args`**, which the format says
  name nothing since no tool ran with them, so an output the harness
  wrote no longer reads as a rewrite of what the tool runs with; the
  otel tool span's `args_rewritten` does the same, and the RFC's
  `decision` section says which decisions' `args` a reader reads.
  `Append` keeps taking an answer with `args`, since files holding one
  exist. RFC 0001's OpenTelemetry section now says what the exporter
  does with a hand-off its run ends without an output: the span ends
  with the run, in the state the path reads for the call, an error when
  in flight, and a later hand-off or the output opens a span of its
  own. (#103)
- **otel marks a first `env` entry after a response as a substitution.**
  A session recorded with no `env` entry and resumed under `WithEnv` in
  a container showed none, while agenteval's strict replay already
  refuses that path. RFC 0001 now says the workspace is absent before
  the first `env` entry, that an `env` entry after a `response` whose
  workspace differs from the one in force, the absent one included, is a
  substitution, and that one before any `response` is not, whatever it
  names; the exporter and the Store decorator read it so. (#148)
- **`ListFilter` selects by `Harness`, `Extra` and `TopLevel`.**
  `Harness` matches the header's harness name exactly, `Extra` matches
  header members member by member in canonical form, and `TopLevel`
  leaves out the subsessions a call spawned; all three decide on the
  header alone, so every store applies them without a scan and the zero
  filter still lists everything. `list` grows `-harness` and
  `-top-level`. (#83)
- **`agentsession list` on a cas store v0.0.15 or earlier wrote now
  says to run `agentsession migrate`**, once, after the per-session
  errors, as `show` and `verify` do; and `cas.ErrLegacyStore` now says
  "stop every writer, take a copy, and run agentsession migrate <root>"
  in place of "open the store for writing to migrate it", which is the
  step v0.0.19 put behind the other two. A product that lists such a
  store read-only passes the library's text on, so the text had to say
  it too. (#190)
- **`agentsession verify <cas-root>` prints every note a failing
  session earns**, where it printed two of the five and dropped the
  notes v0.0.19 added: the note on a run written `resume` that took up
  nothing is printed beside that session's error, under its id, since
  it names the run, and the notes that name no session once at the
  end, in a fixed order. The notes that turn on the format a session
  declared now get it from the store's header, through `List` for a
  store and `Store.Read` for `verify <cas-root> <id>`: the projection a
  session is read from is a file this release writes and declares this
  release's format, so a 0.9 session an early writer of 0.9 wrote
  earned no note on cas. `Store.Project` is unchanged. (#187)
- **`Session.VerifyLinks` checks each subsession link against the
  header of the session it names**, through a resolver the caller
  gives: the target's `parent_session` is the linking session and its
  `spawned_by` is the link's `call_id`, as RFC 0001's `link` section
  now states; a target the resolver does not find is a child that never
  started and passes, a link on a fork's prefix is the origin's and is
  passed over, and a disagreement is `ErrLinkMismatch` in a `LinkError`
  naming the link and the target. `agentsession verify` runs it for a
  session a cas store holds, and for every session of a store, and
  fails on a mismatch, printed as `link <entry> -> <session>  ERROR`:
  it is what a fork remedy for a call ID collision that missed a level
  of subsessions leaves, and `verify` reported nothing. A file names no
  store to find the target in, so `verify <file>` does not check links.
  (#186)
- **export: `final_metrics` counts a custom entry whose data carries
  `usage`** as a model call the path paid for, priced at the `model` the
  data names or else the model in force, which RFC 0001's `custom`
  section now states as the convention for a call that produced no
  `response` entry. A failed fold's summary calls are recorded that way,
  and a configuration whose folds all failed exported the same totals
  as one that never compacted. The exporter names no other package's
  namespace: any custom entry with a top-level `usage` object counts.
  (#184)
- **export: `total_steps` is the number of model calls on the path**,
  its responses, folds, branch summaries and the custom entries whose
  `usage` counts, one each. It was the document's steps plus the model
  calls a fold left out of them, a number reproducible from neither
  the document nor the path. The number changes for every document: a
  run that never folded now reports its model calls where it reported
  its steps, which is lower by its user and system steps, and a run
  that folded reports its model calls where it reported its steps plus
  the calls folded away. `notes` says what `total_steps` counts
  whenever it is not the number of steps, and how many calls a fold
  left out of the steps. (#145)
- **`export.WriteDocument(path, doc)`** writes one document under a
  name the caller chooses, `agent/trajectory.json` for a Harbor trial,
  with its media spilled beside it and the document validated, as
  `WriteATIF`, which now calls it, does for each of its documents; a
  product that wrote the file with `encoding/json` alone kept every
  image inline. (#145)
- **cas: a writer stopped inside its commit no longer stops every
  writer of every process on the store.** A sweep waiting for
  `sweep.lock` held `sweep.lock.next` exclusive for as long as it
  waited, and since v0.0.19 every writer takes that lock shared before
  `sweep.lock`, so a writer that stayed alive and made no progress
  while holding `sweep.lock` shared, stopped by SIGSTOP or Ctrl-Z, a
  debugger or `docker pause`, kept the sweep waiting and every writer in
  every process waiting behind it, with no bound but each one's
  context; in v0.0.18 only the sweep waited. A waiting sweep now holds
  `sweep.lock.next` for two seconds at a time, then lets the writers
  through, who take `sweep.lock` shared beside the stopped holder, and
  waits off the turnstile for a back-off interval that grows before it
  tries again. A stopped holder of `sweep.lock` still keeps a sweep
  waiting until it goes on or is killed, writers are held behind the
  sweep for no longer than two seconds at a time, and a sweep of
  v0.0.19 on the same store still holds them for as long as it waits.
  A sweep beside steady writers passes the turnstile in one turn, so
  the fix for #168 stands; the migration's wait for `sweep.lock` is
  bounded the same way. (#188)
- **cas: `Repair` salvages an entry from any damaged record that still
  spells its hash, and accounts for every hash the damage touched.**
  v0.0.19 salvaged only from a damaged line after the last readable
  append that still spelled `"session":"<id>"` and `"op":"append"`, so
  one damaged byte in either member, or damage to a branch leaf's
  record that a readable append followed, dropped an acknowledged entry
  whose objects were whole without listing it: a one-turn session was
  `ErrUnrecoverable`, and `agentsession repair` printed the head "as the
  log last named it" with nothing about the lost leaf. The log is the
  session's own file and the objects are the evidence, so every hash a
  damaged line spells, wherever the line is, is now salvaged when no
  readable record appends the entry or records it lost, its objects
  read and hash to their names, and its parent is the base or kept; it
  is salvaged where its line is, so later records find it as their
  parent or as an entry they converge. A hash not salvaged is listed in
  `RepairReport.Dropped` with why: no object of it is held, or it is
  what the damage made of a hash the line also spells, its objects do
  not read, its parent is not kept, or a lost record names it. A
  damaged `lost` record that still legibly names an entry is taken at
  its word over the appends before it, a readable one too, since a
  repair would otherwise bring back what recovery told the writer was
  lost; an append after it, by which the writer appended the entry
  again, stands, as after a readable `lost` record. An entry a
  readable record's entry hangs from is reported in `Hidden`, as
  before; `Salvaged` is what only a damaged line names. `agentsession
  repair` says of each salvaged entry whether it is the head. (#189)

## v0.0.19 - 2026-10-01

**On a cas store v0.0.15 or earlier wrote, stop every writer, take a
copy of the store, run `agentsession migrate <root>`, then upgrade the
readers and the writers together.** The reader-first order v0.0.18
gave cannot be followed there: a read-only open of v0.0.16 or later
reads no session of such a store until a writing open has migrated it,
and once one has, no release before v0.0.16 reads it. The order
v0.0.18 gave stands for jsonl and for a cas store already migrated.
A v0.0.16 to v0.0.18 writer opening the store while `migrate` runs may
fail once with `not a directory`; open it again. The `journal` a
migrated store holds is a dangling symbolic link by design: a copy
that follows links (`cp -L`, rsync without `-l`) reports or skips it,
which is harmless, and the next writing open puts it back.

- **`agentsession migrate <cas-root>`** opens a cas store for writing
  and closes it, which migrates a store v0.0.15 or earlier wrote, with
  no harness started to do it. It refuses with `ErrMigrationBusy` while
  a writer of the earlier release holds a session, and exits non-zero
  when a session failed to migrate. A command that meets an unmigrated
  session, and `verify` of a store holding a journal still to migrate,
  now say to run it. `cas.NeedsMigration` reports whether a store holds
  one. (#164)
- **cas: a migrated store refuses a writer of v0.0.15 and earlier
  that the migration did not find.** The migration finds such a writer
  only while it holds a session; one idle between sessions went on
  after it, made the journal again at its next commit and wrote
  sessions in the old layout, which every store open since, and every
  read-only open, refused with `ErrLegacyStore` until the next writing
  open. The migration now leaves a tombstone where the journal was, a
  symbolic link `journal -> layout/journal`, which no open can follow
  since `layout` is a file: that writer's every commit fails (`not a
  directory` on unix; elsewhere its open may succeed and its writes
  fail), and it writes nothing. v0.0.16 to v0.0.18 take the tombstone
  for no journal, except a writing open of theirs that found the
  journal and waited while this release migrated: it fails once with
  `cas: migrate: open …/journal: not a directory`, losing nothing, and
  a retry opens the store. A migration that keeps a damaged journal
  aside now hard-links it there, so the journal is in place until the
  tombstone replaces it. Every writing open puts one in a store that
  has its layout and no journal, a store those releases migrated and a
  new store included. On a filesystem that makes no symbolic link, as
  Windows without the right to make one, there is no tombstone, and
  such a writer still makes the journal again. (#166)
- **cas: the migration holds `sweep.lock` exclusive from before it
  reads the journal until the tombstone is in place.** A v0.0.15 writer
  holds it shared through each commit. Before, a session such a writer
  created while the migration ran, once the sessions were listed, was
  acknowledged with its records in the journal, and the migration then
  removed the journal: the session was left in the old layout with no
  journal for any later open to migrate it from, refused with
  `ErrLegacyStore` by every open, and its entries held only by an old
  log the writer had not synced. Now that writer waits for the
  migration, and its commit then meets the tombstone. On a platform
  without flock the lock is nothing, as it is for sweeps. A migration
  that waits a minute for the lock returns `ErrMigrationBusy`. (#166)
- **`verify` no longer blames early 0.9 writers for a run's source or
  end.** No release checks either as it is appended, only
  `VerifyRecords` afterwards, so a mismatch in a file of any minor,
  0.10 included, now earns its own note: the writer of that run
  computed it otherwise than `ComputeSource`, or `ComputeReason` and
  `Run.Pending`. (#165)
- **`Run.Empty`** reports whether a run's segment holds nothing but its
  start and end, or nothing after its start for a run that was cut. A
  run written `resume` that a subscriber refused, or that was killed,
  before it took up its call is such a run; 0.10's `source` rule still
  reports it with `ErrSourceMismatch`, and `verify` now notes that it
  took up nothing, is not corruption, and that format 0.11 is expected
  to accept it. A resume that adds a message keeps the ordinary note.
  (#172)
- **An instructions part named by hash resolves against any text the
  path gave its id**, as RFC 0001 reads, not only the part in force: a
  delta that hands back to an agent whose parts left force may name
  them by hash. Where the id has had several texts, the one with the
  part's hash is taken, with the source it had, and a hash no text of
  the id has, the one in force included, now resolves nothing; it was
  taken unchecked before. A replace or a compaction's checkpoint
  starts the history afresh. Every file this library wrote reads as
  before; `InstructionsDelta` still names only parts in force, since a
  v0.0.18 reader could not resolve the rest. (#173)
- **RFC 0002 and cas's `ErrCallIDRepeated` exchange error say that a
  line pushed as a session with a base takes its subsessions with it**,
  each under an ID derived from the new session's, as `SubsessionID`
  derives one, theirs in turn likewise, with its `subsession` links
  pointed at them. Left under the old IDs, the subsession for the
  repeated call had the ID of the receiver's own. (#163)
- **cas: packs merge past one small pack.** A merge walked up from the
  smallest pack and stopped at the first at least twice the packs
  below it, so one small pack, from a `Pack` of a quiet store or a
  background pack that caught a commit in flight, kept every later
  commit pack from merging: neither `Pack` nor the 64-pack trigger
  brought the count down, and a store committing lazily gained a pack
  per commit. The split is now taken from the largest pack down, as
  git's `repack --geometric=2` takes it, weighing packs by their size.
  (#169)
- **cas: a commit owing 4 lazily written objects writes them as a
  pack**, down from 32. A header whose `records` name runs and
  dispatches, as agentturn's recorder's does, makes `SyncNever` and
  `SyncOnResponse` commit at every run and dispatch, each owing only
  the few objects written since the last, so the commit pack never
  fired for them. A turn of a run start and four lazy items now takes
  about 7 fsyncs, down from 20; one of two items, 7, down from 13.
  `SyncPolicy`'s doc says that records make the lazy policies commit.
  (#170)
- **cas: a sweep beside steady writers is no longer starved.** A
  writer that found `sweep.lock` free took it shared at once, and
  durable appends hold it through their commit's fsyncs, so back-to-back
  writers left a sweep waiting for its exclusive hold almost without
  end: a sweep of 60,000 unneeded objects removed a few thousand a
  minute. A sweep waiting for the lock now holds a third lock,
  `sweep.lock.next`, exclusive, and a writer holds it shared while it
  takes `sweep.lock`, so a writer arriving once a sweep waits queues
  behind it for one batch. A fork's `Create` commits its origin's log
  before it takes `sweep.lock`, since it may wait there for the
  origin's writer. (#168)
- **cas: `Verify` reports what a crash left of a lost append as a
  leftover, not as corrupt.** A loose object that fails its name and
  that a sweep would not keep, as what recovery recorded lost, is
  reported with the new kind `KindLeftover` (`"leftover"`), which
  `Report.OK` does not count: nothing reads it, and a sweep past its
  grace removes it. Before, `Verify` and `agentsession verify` reported
  corruption for that window after a power cut. An object a live log
  names is still `corrupt`, and so is every such object when the keep
  set cannot be worked out, as past a damaged log. `agentsession verify
  <cas-root>` prints leftovers and does not fail on them. (#171)
- **cas: `Repair` salvages an entry only a damaged last append record
  names.** The last append record has no child whose envelope names its
  entry, so damage to it dropped that entry, committed and acknowledged
  as durable, unreported, and the next sweep removed its objects. An
  append record spells the entry's hash twice, as `entry` and `head`,
  and one damaged byte spoils at most one: a damaged line after the
  last readable append that still names the session and an append now
  has each hash it spells salvaged when the entry's objects read and
  hash to their names and its parent is the base or kept, reported in
  the new `RepairReport.Salvaged`. It is the head only when the line
  names it as its head. When a damaged line follows the last head the
  repair could read, the new `RepairReport.Unread` is set and `Named`
  is empty, and `agentsession repair` no longer says the head is "as
  the log last named it", but that a damaged line may have moved it or
  appended entries the repair cannot name. While a `damaged-*` log is
  kept, a sweep keeps every object any well-formed hash in it names,
  not only what its readable records name. (#167)
- **`CanonicalRequest`** returns a request as its canonical JSON (RFC
  8785) decodes, every member inside opaque JSON in canonical order. A
  rebuilt request equals the one sent under canonical JSON, not in
  bytes: a cas store gives a tool's parameter schema back with its
  members sorted, and jsonl gives them as written, with one request
  hash. A renderer that turns a request into tokens passes the live
  request and the rebuilt one through it alike to render the same
  bytes from both. RFC 0001's Goals now say byte for byte in canonical
  form, as its normative text already did; `Context.Request` and the
  cas and jsonl package docs say which store gives which. (#175)
- **ATIF export fills `metrics.logprobs`** from the step's
  `output_text` logprobs, in item order and then part order, the order
  its message is built in. ATIF gives one per completion token, so it
  is filled only when the record covers them all: every output item of
  the step a message, every part an `output_text` carrying logprobs,
  no refusal, and no reasoning tokens. Otherwise it is left out, and
  the raw items under `extra` keep what logprobs there are. A step with
  logprobs and no usage gets `metrics` holding them alone.
  `completion_token_ids` stays empty: Open Responses carries no token
  IDs. (#176)
- **`VCS.Unknown` and `VCS.SetMember`** hold the members of `vcs` the
  format does not define, as `Workspace`'s do, so a harness can write
  and read a namespaced member inside `vcs`, such as the identity of a
  working tree's contents, which `revision` and `dirty` cannot give:
  two dirty trees on one revision compare equal. Such a member was
  already kept as read and written back; it is now a field, and a
  caller that replaces `VCS` whole drops it, as one that replaces
  `Workspace` does. RFC 0001 and the Go docs say a harness records a
  tree's identity in a namespaced member, in the entry or inside
  `vcs`, and that a change to any `env` member other than `workspace`,
  those the format does not define included, is not a substitution,
  which the rule already implied. No 0.10 file means anything new.
  `EnvEntry.SetGit` keeps the members of the `VCS` it replaces, and the
  ATIF export's env `extra` now carries a `vcs`'s namespaced members,
  which it dropped before. (#177)
- **`Reader`: a store reads a session without holding it.** The new
  optional interface's `Read(ctx, id)` is implemented by cas, jsonl,
  sqlite and `MemoryStore`. It takes no lock, writes nothing, the
  recovery an `Open` would write included, and keeps nothing, and it
  returns a session of the caller's own, read afresh from storage even
  when the store holds the session open, so moving its leaf moves no
  writer's and no append reaches it. A session being written is read
  as a read-only store reads it: what the store has recorded, a torn
  tail cut in memory, and on cas a lazy append whose objects are
  present; so it can show an append its writer has not yet made
  durable, which a crash can take back, and each store's `Read` says
  what does better. A leaf moved through `Session.Branch` and not
  recorded is not read. A process that searches sessions beside the harness writing
  them, in the same store, used to have to `Open` each and `Release`
  it, which kept every session it read from other processes, or freed
  ones its own writers were using, since `Release` frees the store's
  one hold whoever opened the session; it now calls `Read`, or opens a
  second store read-only. `Open` and `Release` on the `Store` interface
  and on each store say so. `storetest.Options.Second`, a second
  writing store beside the first, lets the new `Read` case show that a
  read takes no hold. (#174)
- **cas: a read-only `Open`, and `Read`, of a session deleted part way
  through report `ErrNoSession`.** Neither holds a lock a delete waits
  on, so a delete, and a sweep of the session's objects, could land
  between reading the log and loading the entries, and the read failed
  with the missing file's error. A session deleted and created again
  under its ID in that window is now read again; before, the read
  failed on the old session's objects, or, when they were not yet
  swept, returned the old entries under the new header. (#174)
- **sqlite: an `Open` whose rows fail to load lets the session's hold
  go.** The hold was claimed before the load and kept, with the
  session not open, until the store closed. (#174)
- **sqlite: a session is loaded in one read transaction.** Its header
  and its entries were two reads, so a read-only `Open` beside a delete
  could return the session's header with none of its entries, and no
  error. (#174)

## v0.0.18 - 2026-10-01

**The format is 0.10**, and a 0.9 file is a 0.10 file. 0.9's rules
were amended in place after writers of it were released, so a 0.9
header could not say which a file was written under; a writer now
raises a 0.9 file to 0.10 before it appends, so
every 0.9 reader, v0.0.12 to v0.0.17, refuses the file from then on,
the early writers among them. **Upgrade every reader of a store,
agentturn, agentkit and agenteval included, before any writer runs
this release.** A cas store v0.0.15 or earlier wrote is the exception:
no reader of v0.0.16 or later reads it until a writing open has
migrated it, so stop every writer, take a copy, open it for writing
once with this release, then upgrade the readers and writers together
(#164). RFC 0001 is draft 0.10, and Versioning gains the rule
that a released minor's rules do not change. (#132)

- **An answer may end a call dispatched only elsewhere in the
  session.** A writer that rebases to a point between a call and its
  `dispatch` leaves a call that may have run; 0.10 lets an `answer` end
  it, where 0.9 left only a `reject`, which says the call never ran, or
  a second `dispatch`. Such a `reject` still reads, and RFC 0001 says a
  writer SHOULD NOT write one. Only a `dispatch` naming the call by its
  call ID counts. `Call.State` reads such a call as `CallUnknown`, not
  `CallNeverStarted`, and the otel exporter likewise.
  `Session.Dispatches` returns a call's dispatches on every branch.
  (#157)
- **`Session.DeclaredFormat`** returns the format a file's header named
  when it was read, before `Read` raised it in memory, and `verify`
  notes an early 0.9 writer only for a file that declared 0.9; for a
  file of an earlier minor it notes that the minor did not forbid what
  failed. (#134)
- **`Scan` verifies a session file without decoding its entries**:
  each line's I-JSON test, its `id` against the hash of its canonical
  bytes, its `ts` spelling, its parent and its `parents` under the
  convergence rules, and the types of `legacy_id` and `normalised`, with
  the same checks `Read` makes, blank lines and a cut last line taken
  as `Read` takes them; it yields each entry as a `RawEntry` whose
  `Decode` decodes it when asked. It reads about 4 times as fast as
  `Read` on small lines and 5 times on 100 KB ones. A fuzz
  test holds `Scan` to `Read`. A file before 0.5, which `Read`
  migrates, is refused with `ErrScanMigrated`. (#127)
- **`Read` hashes the line, not its own encoding of the entry**: RFC
  0001 now says a reader computes both hashes from the line's members in
  canonical form. A line `Read` refused with `ErrBadID` because its
  fields wrote the entry back otherwise — a `link` with no `session`, a
  `label` with no `target`, a message whose `content` is a string —
  now reads, and `Write`, `MarshalEntry` and every store write it back
  as read, with its id, until a caller changes a member. A line whose
  id was computed over such a re-encoding is now refused. A `parents`
  reference is read by its members' exact names, so `{"Entry": …}`
  names no entry and is refused, and `"parent": ""` is refused with
  `ErrBadID`: a root's parent is `null`. (#127)
- **`Append` keeps a read entry's `parents` in the order its line
  has them.** It sorted them as a writer must, which changed the id of
  an entry read from a file that had them in another order, so a store
  re-appending a read session refused it. An entry the caller builds is
  still sorted.
- **`export.ItemsFrom` makes up call IDs in the alphabet and length
  every provider takes**: a repeated native ID's characters outside
  letters, digits, `_` and `-` become `_`, and the made-up ID is at
  most 64 characters, as agentturn's renamer has it. (#136)
- **cas: `Store.Repair` rewrites a session's damaged log, and
  `agentsession repair <cas-root> <id>` runs it.** A log record that
  fails its checksum keeps the session from opening and every sweep of
  the store from running; before, `Delete` was the only way past it.
  Holding the session's lock, a repair keeps every record that still
  reads and, of the entries those append, the ones whose objects are
  whole and whose parent is the base or a kept entry. A parent whose
  record the damage hid is kept when its objects, and its ancestors',
  are whole: the child's envelope names it by its hash. An entry
  hanging from a dropped one, or converging one, is dropped and
  reported. The head is the kept entry the last readable head record
  names, or else the latest kept leaf, and the report says which. The new log is written
  durably and renamed into place, and the damaged one is kept in the
  session's directory as `damaged-<time>`, which `Verify` reports until
  it is removed. `RepairOptions.DryRun` reports what would be kept and
  dropped and writes nothing, on a read-only store too. A repair
  refuses a log whose damage cost no record with `ErrNotDamaged`, and one that would
  keep nothing with `ErrUnrecoverable`, which points at `Delete`. While
  a `damaged-*` file is there, a sweep keeps every object its readable
  records name and the ancestors those hang from; what only a damaged
  record named cannot be known, and is swept once nothing else names
  it. (#153)

## v0.0.17 - 2026-10-01

The format is unchanged. RFC 0002's exchange section gains a refusal,
and RFC 0001's conformance list names three cases `VerifyRecords`
now checks.

- **`VerifyRecords` holds a session to the rest of RFC 0001's records
  rules.** A function call with an empty `call_id` is reported with
  `ErrCallIDEmpty`, which `Append` now returns too (#135). A `run`
  start whose `source` is not its segment's shape, `resume` when the
  segment's first output, decision or dispatch takes up a call pending
  when the run began and `input` otherwise, is reported with
  `ErrSourceMismatch`; `ComputeSource` gives the shape (#147). The rules
  that rest on the header's `records` promise apply to the entries
  after a fork's `base`, as the RFC says, so a fork promising
  `dispatch` of a session that promised nothing verifies (#144). An
  output the fork writes is owed a dispatch, whoever made the call,
  since the fork ran the tool, unless the call was answered; a fork
  may answer a call its prefix made without one, since a dispatch in
  that prefix may have gone unrecorded.
- **`Call.State` reads a call a fork's prefix made, with no dispatch,
  as `CallUnknown`**, not `CallNeverStarted`: the fork's promise covers
  what the fork wrote, and the origin may have run the call unrecorded.
  A call from `Session.Calls` or `Session.PendingCalls` knows whether
  it is in the prefix; one from `Calls` over a bare path is taken to be
  the session's own. The otel exporter reads it the same way.
  `verify` notes both new errors in a 0.9 file as ones v0.0.12 to
  v0.0.14 may have written.

- **cas: an exchange that would merge two function calls with one
  `call_id` is refused** with `ErrCallIDRepeated`, as RFC 0002 now
  says. Two stores each appending a branch cannot see the other's
  calls, so only the merge finds the collision; before, the push
  landed and left a session that failed `VerifyRecords`. A repeat the
  sender already holds, as a session written before the rule may, is
  carried as it is. The refusal holds for every later exchange of that
  session between the two stores, so one pushes its line as a session
  with a base and deletes its copy. (#124)
- **cas: a store that cannot write refuses a handover** with
  `ErrReadOnly` or `ErrStopped` before the receiver commits. Before,
  the receiver became the record and the sender could not clear its
  own mark, leaving two records. (#143)
- **jsonl: `SyncNever` fsyncs an entry whose type the header names in
  `records`**, as RFC 0001 requires before the side effect it
  precedes, as cas has since v0.0.16. (#146)
- **cas: a sweep lets waiting writers in between its batches.** A
  writer that finds `sweep.lock` taken holds `sweep.lock.want` shared
  until it has the lock, and the sweep waits for those writers before
  retaking it. Before, one append could wait through nearly the whole
  prune. (#141)
- **`agentsession verify <cas-root>` checks each session's request
  hashes and records** after the store's own walk, as `verify <root>
  <id>` does, printing only what fails, and exits non-zero on any, or
  on a session it could not check. Before, a store whose sessions
  broke the records rules reported no problems. (#133)
- **cas: a commit owing many lazily written objects writes them as one
  pack.** Past 32 objects, a commit writes them into a pack, fsyncing
  the pack, its index and their directory, and removes the loose
  copies, rather than fsyncing each object and, since objects were
  spread across directories, each object's directory. Committing 101
  lazy appends takes 13 ms, down from 26 ms; 500 take 32 ms, down from
  106 ms. A store also packs on its own once it holds 64 packs, which
  merges the smallest: it looks after each `Sync` and `Release` and at
  `Open`, so packs a killed process left are merged by the next. A
  caller's `Pack` or `Sweep` waits for a pack the store runs on its own
  rather than return `ErrSweepRunning`. (#142)
- **cas: one corrupt object no longer keeps every pack from merging.**
  A merge takes an object a pack holds damaged from another pack that
  holds it whole, and keeps only a pack holding an object no pack has a
  good copy of, for `Verify` to report.

## v0.0.16 - 2026-10-01

The format is unchanged. RFC 0002's durability section is rewritten: a
session is a ref, and its log is its own write-ahead log.

- **cas: each session's log is its write-ahead log; the store-wide
  journal is gone.** An append is accepted when its record reaches the
  session's log and committed when the log is fsynced after its
  objects; appends a writer leaves uncommitted are the session's
  **working state**, which `WithSync` already allowed and a crash may
  take. Nothing wider than a session is written to accept an append or
  read to recover one: opening the store reads nothing, a session
  recovers from its own log when opened, and there is no journal to
  replay or compact. A session is created by renaming a staged
  directory into place and deleted by renaming it away, each in one
  step. A fork is created only once its origin's log is committed
  through the base. What exchange receives, and an import, is committed
  before it is acknowledged, and a sender commits before it pushes.
  `Sync` is a commit on its own. A log record that fails its checksum
  keeps the session from opening, since the log is its only record,
  and `Verify` reports it as a `log` problem; `JournalDamage` is now
  `LogDamage`. Blocks a crash left unwritten are cut, from the first,
  as the loss of an uncommitted tail instead, since no fsync of the
  log finished after them; a zero byte that is no such block is
  damage. A cut that drops a commit a later record followed, which
  only the medium unwriting a committed sector leaves, keeps its bytes
  beside the log as `cut-<time>`, and `Verify` reports them; the
  commit in flight at a crash, whose records may reach the disk before
  its fsync finishes, is a crash's loss and leaves none. After any fsync of its data fails, a store writes nothing
  more and returns `ErrStopped` until it is opened again; it still
  reads. Linux reports a failed writeback once and keeps the pages it
  failed to write in memory as though written, so recovery that keeps
  working state writes it, and the log, as new files, and a commit
  writes its own copy of an object it did not write rather than fsync
  another's; a copy that takes the place of an existing file is
  written durably. On Windows a file is opened for writing to be
  fsynced, as FlushFileBuffers requires, and a directory is not
  fsynced, which NTFS has no call for. The package documentation says what is left between
  processes. A
  read-only store serves exchange only what the session's writer's log
  shows committed. Exchange between a store and itself returns
  `ErrSameStore`.

  **Migration:** the first writing open of a store written by v0.0.15
  or earlier rewrites each session's log from the journal and retires
  the journal, under the gc lock and holding every session's lock, so it
  returns `ErrMigrationBusy` rather than race a writer of the earlier
  version that still holds a session: stop those first. A crash part
  way is finished by the next writing open. A session that fails to
  migrate is reported when opened, and the journal kept for another
  try; `Verify` reports the kept journal, and the rest of the store
  opens. Only a session whose log is still in the earlier format is
  locked and migrated, so a kept journal neither blocks an open on a
  session another process holds nor rewrites a damaged log of this
  version, whose damage is reported instead. Migration never removes a
  session outright: one the journal cannot vouch was deleted is
  migrated from its files, and one that was is renamed into the trash.
  Any damage in the journal counts against every delete it records, so
  a session deleted before migrating whose header is still on disk
  comes back. A read-only open reads the migrated sessions and reports
  `ErrLegacyStore` for the rest.

  A writing open records the store's layout in a `layout` file at its
  root, once nothing is left to migrate, and an open refuses a store
  whose file names a layout it does not read with `ErrLayout`. **v0.0.15
  and earlier cannot read a store this release has migrated or
  written**, and do not know the file: they fail every session with
  "not a usable name". Keep a copy of the store from before the first
  writing open if rolling back may be needed.

  Object directories are made as their first object needs them, and
  `Pack` and `Sweep` remove the ones left empty for an hour, so a small
  store holds no more than its objects use; the commit that names an
  object in a directory not yet known durable syncs its space's
  directory too. A directory is known by its inode's generation as well
  as its inode, on little-endian Linux, so one made again in a
  removed one's place is not taken for it. Where the filesystem keeps
  no generation, as tmpfs and overlayfs, or on another system, a store
  never prunes its object directories, and knows them by device and
  inode until some store that reads generations has pruned the store,
  which it records in `objects/pruned` before the first removal. The
  first pack syncs the pack directory it makes into `objects`.
  A sweep removes what a crash left of an append recovery recorded
  lost, so `Verify` stops reporting it as corrupt.

  `Sweep` refuses while any session's log has a record it cannot read,
  since that record could name what the sweep would remove: one damaged
  log holds up sweeps of the whole store until that session is repaired
  or deleted.

  A lazy append takes 0.15 ms, down from 1.2–1.9 ms, and opening a
  store takes microseconds at any size. Sessions of one `Store` no
  longer wait on each other: each holds its own lock, through its
  commit's fsync and its recovery, and an automatic pack runs with no
  session's lock held, in the background.
- **cas: `SyncNever` commits an entry whose type the header names in
  `records`**, as RFC 0001 requires before the side effect it
  precedes; every other append stays lazy.
- **cas: an append recovery found lost stays lost.** Recovery that cut a
  lost lazy append wrote a sync record, which the next open took to mean
  the lost append was durable: it came back into the log and the session
  failed to open on the objects the crash took. Without the sync record,
  a durable append made after recovery would have been cut instead.
  Recovery now logs a `lost` record for each append it cuts before the
  sync record. A store left by v0.0.15 in that state still fails to open
  that session after migrating.
- **cas: a session's holder says when its working state is committed**,
  with a sync record beside a durable append and on `Sync`, `Release`
  and `Close`, so a later open does not read and hash each lazy
  append's objects to find them present.
- **cas: objects at scale.** `Pack` and `Sweep` write packs from where
  objects are rather than from their bytes in memory, falling back to
  another copy of an object that fails its name. `Pack` merges packs
  geometrically, and a writing store packs on its own once its loose
  objects look to pass about 4096. Pack indexes are mapped rather than
  read, and checked in full by `Verify` rather than at every open.
  Lookups try the packs before the loose path, and a read of a copy
  that fails its name tries the others. A flush fsyncs its objects
  concurrently: releasing a session of 101 lazy appends takes 119 ms,
  down from 1.45 s.
- **cas: lookups and listings follow what is asked.** The index of which
  session holds what is built only for a fork whose named parent does
  not hold its base. `List` filters on the header first and uses a
  `summary` kept beside each session's log while the log is unchanged.
- **`Read` is a quarter faster on small lines and allocates 60% less.**
  Canonical form, the I-JSON check and member splitting walk the bytes
  rather than decoding through `encoding/json`, handing what they do
  not handle to the decoder path, and each line is tested once.
- `BenchmarkRead` runs again (it reused one call ID), and cas has
  benchmarks for appends, opens and listings, and an opt-in scale test
  (`AGENTSESSION_SCALE=1`).

## v0.0.15 - 2026-09-29

Draft 0.9 is amended in place again.

- **No dispatch follows a call's output.** The output ends the call;
  a harness that runs the tool again has made a new call. `Append`
  refuses one with `ErrCallCompleted`, and `VerifyRecords` reports
  one. v0.0.14 accepted it, and the otel exporter then left a span
  open.
- **`source: resume` skips messages before the take-up.** A run is a
  resume when its first function call output, decision or dispatch
  takes up a call pending when it began, so a harness that writes the
  approval a person typed before the output still writes a resume.
  v0.0.14 counted any item, so that run was an `input`.

## v0.0.14 - 2026-09-29

Draft 0.9 is amended in place again, from an independent review of
v0.0.13.

- **A call ID names one call in a session, on any branch, and is
  never empty.** A subsession's ID is derived from it, so two branches
  reusing one derived the same child. `Append` checks a set of the
  session's call IDs rather than reading the path, and refuses a
  function call with no `call_id`; `VerifyRecords` reports a call ID
  two branches share. A writer whose provider gives the same ID again
  on a new branch writes one of its own. Replicas that each append a
  branch with the same call ID are not yet reconciled: the store that
  receives both holds a session `VerifyRecords` reports. The RFC adds that a writer that
  makes up its own IDs sends them to the provider, or omits
  `request_hash`, since the request the path rebuilds must be the one
  sent.
- **A decision or dispatch names its call by `target`**, and its
  `call_id` must be that call's. `Append` refuses one whose target is
  no function call on the path or names another call, with the new
  `ErrBadTarget`, and `VerifyRecords` reports one, and one whose
  target names nothing. `Calls`, and so every reader of calls, binds a
  decision or dispatch to the call its target names, falling back to
  the latest call with its ID when the target names no call, and an
  output to the latest call with its ID.
- **A `reject` is for a call with no output.** `Append` refused an
  `answer` after the output and took a `reject`, which also hid a
  missing dispatch from `VerifyRecords`; it now refuses both with
  `ErrCallCompleted`, and `VerifyRecords` reports both.
- **`source: resume` is the run's opening shape**: its first item,
  decision or dispatch takes up a pending call. v0.0.13 let an entry
  anywhere in the segment decide it, which the writer of `start` could
  not know.
- **A run's calls are found by binding**, so in a file that repeats a
  call ID a run that answers the later call no longer lists the earlier
  one as pending.
- **Appending an entry the session holds is a no-op again** whatever
  followed it; the call rules ran before the held check and refused
  one.
- **Appending is faster on long paths.** A decision or dispatch reads
  only the entries about its call, and a function call checks a set.
  Each append still walks the path, so appending a long session costs
  the square of its length, with a smaller constant: 5,000 calls with
  a dispatch and an output each took a third of v0.0.13's time on one
  machine.
- **otel binds as the library does.** In a file that repeats a call
  ID the exporter matched the output to the first call and emitted no
  span for the later one. A dispatch or decision after a call's output
  no longer starts a span that never ends.
- **`export.ItemsFrom` gives a repeated or missing tool call ID one of
  its own** (`call_0_2`, in the alphabet every provider takes), and the
  step's observation results take its calls in order, so a valid ATIF
  document that numbers calls per turn, or repeats one in a step,
  appends.
- **`agentsession verify` notes when a 0.9 file breaks a rule 0.9
  gained after v0.0.12 and v0.0.13**, which may mean one of them wrote
  or appended to it rather than that it is corrupt. The RFC asks a
  reader to say the same.
- **Appending again a held entry with no `call_id`**, which an
  earlier writer could produce, is a no-op, and a reject after both a
  dispatch and an output is refused as `ErrRejectDispatched` by both
  `Append` and `VerifyRecords`.

## v0.0.13 - 2026-09-29

- **A run's calls include the earlier calls it took up.** RFC 0001
  draft 0.9 is amended in place: a run's calls are those on its
  segment and those made before it that the segment holds a decision,
  dispatch or output for, and its pending calls are those of them with
  no output on the path. `Run.Calls`, `Run.Pending`, `EndRun` and
  `ComputeReason` read them so. A resume whose policy holds a call a
  crash left never started, before any model call, now ends
  `input_required` with that call in `pending`; it read `aborted` with
  an empty list, and a writer that wrote `input_required` failed
  `VerifyRecords`. A call an earlier run left and this run does not
  touch is still not its call, and is not in its `pending` list:
  `Session.PendingCalls` reads every call the path left open. `source`
  follows: a run whose segment takes up such a call by a decision or
  dispatch is a `resume`, where the RFC asked for its output.
- **`CallRejected`.** A call whose `reject` is on the path and whose
  refusal output is not, since the record stopped between the two,
  reads as `CallRejected` rather than `CallNeverStarted`, or
  `CallUnknown` in a file that does not record dispatches: it is owed
  that output and nothing else, and must not be run. The RFC says so
  beside the same rule for `answer`. The otel exporter reports the
  state for a rejected call the record left without its output.
- **Nothing but its output follows a `reject`, and a `reject` follows
  no `dispatch`.** `Append` refuses a decision after a `reject` with
  `ErrCallRejected`, and a `reject` for a dispatched call with the new
  `ErrRejectDispatched`; a call that may have run is ended by an
  `answer`. `VerifyRecords` reports both in a file another writer
  produced. A `hold` after a `reject` read as a call waiting on an
  answer. This also refuses an `answer` after a `reject` (#103).
- **A call ID names one call on a path.** The RFC now says so: a
  writer whose provider repeats an ID, or gives none, writes one of its
  own. `Append` refuses a function call whose call ID is already on the
  path with the new `ErrCallIDRepeated`, and `VerifyRecords` reports
  one. In a file that repeats one, `Calls` takes what follows to name
  the latest call with the ID; it folded every repeat into the first
  call, so a later call's decisions, dispatch and output landed on the
  earlier one. (#121)
- **0.9 is amended in place.** A 0.9 file v0.0.12 wrote may fail
  `VerifyRecords` under these rules: a run end whose run took up a call
  made before its segment and left it without an output, a decision
  after a `reject`, a `reject` after a `dispatch`, or a repeated call
  ID.

## v0.0.12 - 2026-09-29

- **RFC 0001 draft 0.9; the library writes `agentsession/0.9`.** One
  element and a paragraph in the `config` section. A 0.5 to 0.8 file
  reads as it stands, with nothing rehashed; v0.0.11 refuses a 0.9
  file, as a 0.x reader refuses a later minor.
  `testdata/sessions/v0.8/replay.jsonl` keeps the 0.8 fixture as
  v0.0.11 released it, and a test reads it. 0.8 kept the omitted
  list in force until a config changed it, but a config that changed
  it wrote all of it: under a memory at its budget every save of a new
  fact and every forget moves a part across the budget, and one part
  moved rewrote 475, 37 KB and 12% more than the joined string.
  `instructions_omitted` now takes the `{"keep":n}` element
  `instructions_parts` took in 0.7, counted by the same cursor over
  the list in force, and the same save is 93 bytes. `OmittedPart.Keep`,
  taken only from a positive integer written as digits, and
  `OmittedPart.ID` is now `omitempty`. `Settings.OmittedDelta` returns
  the member that takes the list in force to a new one: nil when
  nothing moved, `[]` to clear, and otherwise every run of unchanged
  parts in order as a keep. The context resolves each keep against the
  list before its entry, so `Settings.InstructionsOmitted` and a
  compaction's checkpoint hold the list whole; a keep that cannot be
  satisfied stays in the list as written, which
  `OmittedPart.Unresolved` reports. `Append` refuses a keep carrying
  other members, a list with a keep that names an id twice, and a keep
  in a replace, which discards the list it counts over. `describe`
  prints a keep as `+n`, and `show` an unresolved one. The writer half,
  writing keep runs, is agentturn/session's. (#115)
- **cas packs its objects, as git does.** Each envelope and body was a
  file of its own, so a store of 220-byte objects took several times
  its bytes on disk. `Store.Pack` moves loose objects into one
  immutable pack with a sorted index, named by its checksum, and
  `Sweep` is now git's gc: it repacks everything the store holds into
  one pack and drops what nothing needs, sparing a young unneeded
  object by writing it back loose with its pack's age. `Import` and an
  exchange write what they bring as a pack. `Summary.Size` is the
  bytes of the session's own objects, carried in the log, where it was
  the size of the log. (#106)
- **cas has a read-only open.** `WithReadOnly` takes no session lock,
  recovers in memory and refuses every write with
  `agentsession.ErrReadOnly`, so an operator can read, project and
  verify a session a harness holds, and a read of an idle one no
  longer locks the harness out of it. (#107)
- **The cas journal is checksummed, and recovery only adds.** A
  flipped byte in a journal record was skipped as a torn write, and
  recovery then rewrote the intact log without that append, or left a
  session that would not open. Each record now ends in a CRC-32C, and
  a whole line that does not read is reported as damage; a crash cuts
  a record short only at the journal's end. A log holding entries the
  journal lacks keeps them, and the head does not move back past them.
  Records written by v0.0.11 have no checksum and read as before.
  (#108)
- **A cas sweep waits for writers rather than stopping, and does not
  block its own process.** It stopped with `ErrSessionLocked` at the
  first object a writer in another process held, and held the store's
  mutex for its whole run. It now builds its keep set and pack without
  either, waits for writers until its context ends, and holds the
  sweep lock only for a short last step that rescues anything
  committed since it looked. A second sweep or pack gets
  `ErrSweepRunning`. (#109)
- **cas appends cost fewer fsyncs, and a writer may choose when to
  pay them.** HEAD, the log and the mark are indexes the journal
  rebuilds, now written without an fsync, and a commit syncs each
  directory it touched once: a durable append is five fsyncs where it
  was seven. `WithSync` takes jsonl's policies, `SyncEveryAppend`,
  `SyncOnResponse` and `SyncNever`, with `Store.Sync`; a lazy append's
  record says so, the next durable commit flushes its objects first,
  and after a crash a lazy append whose objects were lost is gone with
  what followed it, not damage; a store that recovers a session
  holding another process's unsynced lazy appends syncs them first,
  and `Release` syncs what this store left. `Result.Durable` says
  which an append got. (#110)
- **cas List and Delete after a crash.** List no longer yields an
  error for a directory a crash left without a header, nor lists a
  session the journal deleted, and Delete succeeds once its record is
  committed, leaving the directory to recovery. (#111)
- **cas push and fetch.** `Store.Push` and `Store.Fetch` carry a
  session's closure between two stores as RFC 0002's exchange section
  describes: admission parent first as one pack, the log merged as a
  set, the head moved by compare-and-swap or force on a push and only
  forward on a mirror's fetch, a push only from the record, and a
  handover that makes the receiver the record before the sender a
  mirror. A mirror can now follow its record. (#113)
- **cas names a corrupt object, and verifies a whole store.** Every
  object read is checked against its name, and one that fails is
  reported as `ErrCorrupt` with its hash and path, where it surfaced as
  a bad line of a file cas assembled, once for each session sharing
  it. `Store.Verify` walks the store as git fsck does: journal records,
  loose objects, packs, every entry held and every session. (#114)
- **Appending an entry the session holds is a no-op in every store.**
  RFC 0002 makes a second append of the same type, content and parent
  at the same `ts` one entry, reported as such. jsonl wrote its line
  again, so every reader then reported a repeated id, and sqlite failed
  the append on the database's uniqueness rule, so a writer retrying an
  append whose acknowledgement it lost got an error for one that had
  succeeded. Both now return the entry's id and write nothing, as cas
  did, and the store conformance suite holds every store to it. (#119)
- **`sqlite.Open` refuses another program's table of its names.** A
  file holding a foreign `entries` table, such as the one
  agentmemory/sqlite v0.0.5 wrote, failed with `no such column: id`
  and kept the `sessions` table and indexes created before it. `Open`
  now checks each existing `sessions`, `entries` and `holders` table
  against the columns the store gives it, names the table, its columns
  and the wanted ones, and applies the schema and its migrations in one
  transaction, so a refusal leaves the file as it found it. (#116)
- **The OpenTelemetry env event carries every workspace member and
  marks a substitution.** It copied `workspace.host` and
  `workspace.instance` by name, so a substitution through any other
  member, such as the node a pool rescheduled a sandbox onto, left two
  env events that read the same while the session and a strict replay
  said the file system changed. Every string member of `workspace` is
  now `workspace.<member>`, by key after `workspace.kind` and
  `workspace.ref`, and an env event whose workspace is not
  `SameWorkspace` with the one in force before it carries
  `agentsession.substitution=true`, from `Export` and from `Wrap`
  alike; a first env entry is not a substitution. (#117)
- **The CLI reads a cas store, and `verify` of nothing fails.** It
  took only a file and a jsonl root, and a cas session's directory
  holds `header`, a valid session file with no entries: `verify` of it
  printed `0 verified, 0 without hash, 0 failed` and exited 0 for a
  session whose entries it never read. `list <cas-root>` now lists a
  cas store, and `show`, `verify` and `export` take `<cas-root> <id>`,
  open the store with `cas.WithReadOnly`, so beside a writer holding
  the session's lock, and read the session as the file `Project`
  writes, so the output is what that file gives. A path inside
  `sessions/<id>` is read as that session through the store, with a
  note on stderr. `verify <cas-root>` runs `Store.Verify` and prints
  each problem and a count. `verify` says how many entries it read and
  had their ids checked against their hashes, and fails on a file with
  a header and no entries, and on a store with no sessions, since
  nothing was checked. (#105)
- **A store raises a session's format when it first appends to it.**
  A header was written once, at creation, so a 0.7 session v0.0.11
  had continued still said 0.7, and v0.0.10 read the 0.8 records in
  it by 0.7 rules, appended what 0.8 forbids, and reported the rest
  as hash mismatches. Every store now writes `agentsession.Format`
  into the stored header before this package's first append to a
  session whose header names an earlier minor, so an older reader
  refuses the session as a later format. The header is not hashed,
  so no id moves. cas writes its `header` file; sqlite updates the
  row in the append's transaction; jsonl rewrites the file once, the
  raised header and every later byte as it was, synced and renamed
  into place under the session's lock, and appends to the new file.
  An open, a read-only store and an append the session already holds
  change nothing. jsonl and sqlite leave a header before 0.5 alone,
  since a reader rehashes the entries of such a file and would not
  under a raised header; RFC 0001 puts appending to one out of scope,
  and cas never holds one, since an import migrates it. RFC 0001 now requires the raise of a writer, and RFC 0002
  of a store. (#112)

## v0.0.11 - 2026-09-29

- **RFC 0001 draft 0.8; the library writes `agentsession/0.8`.** One
  optional member, one verdict, and paragraphs in four sections. A
  0.5, 0.6 or 0.7 file reads as it stands, with nothing rehashed;
  v0.0.10 refuses a 0.8 file, as a 0.x reader refuses a later minor.
  Two rules read a 0.7 file differently, stated in the RFC: the
  omitted instruction parts stay in force past the entry that wrote
  them, and a run whose pending call is held after its dispatch ends
  `input_required` rather than `aborted`. No request and no hash moves
  with either. `testdata/sessions/v0.7/parts.jsonl` keeps the 0.7
  fixture as v0.0.10 released it, and a test reads it.
- **Omitted instruction parts stay in force.** The RFC said
  `instructions_omitted` applied to the entry that carried it, so a
  writer with a memory larger than its budget repeated every omitted
  part on every delta: 474 of them cost 37 KB a memory write, more
  than the joined string the parts were meant to beat. The list is
  now in force until a later config carries the member: a delta
  without it leaves it, `[]` or a `replace` without it clears it, and
  a compaction's checkpoint carries it. `Settings.InstructionsOmitted`
  holds the list in force, `Context.InstructionsOmitted` returns it,
  and a compaction and `Continue` carry it over. `ConfigEntry`'s field
  is now `omitzero`, so an empty, non-nil list is written as `[]`, and
  `null` is absent. A checkpoint member the typed field cannot hold
  exactly, one that is not a list of parts or a part whose id is
  spelled `ID`, is kept as written and none is in force, so a 0.7
  checkpoint carrying one still verifies. `describe` prints a clearing
  `[]` as `omitted cleared`. (#97)
- **A dispatch carries its idempotency key.** `DispatchEntry.IdempotencyKey`,
  promoted only from a non-empty string, and `WithIdempotencyKey`. A
  hand-off that repeats another carries its key, and a new key is a
  new operation, which a harness mints for new arguments.
  `Call.IdempotencyKey` returns the last dispatch's key, the one a
  further run repeats, and `Call.DispatchedArgs` the arguments that
  dispatch ran with, since a key paired with later arguments would
  replay the wrong operation; `Call.Args` stays the arguments a new
  hand-off runs with. The key has to outlive the process that minted
  it, and a harness that wrote it as a member of its own could not be
  read by another. On read the member moves out of
  `EntryBase.Unknown` into the typed field, so code that looked for it
  in `Unknown` finds it gone. `describe` prints it. (#98)
- **A second dispatch is a second hand-off.** `Call.Dispatches` holds
  every dispatch in path order, with `Dispatch` still the first. The
  ATIF projection keeps the first under `dispatch` and, for a call
  handed over more than once, lists every one under `dispatches`,
  where it used to overwrite the first with the last. otel opens a
  tool span per hand-off, carrying `agentsession.call.dispatch`, the
  hand-off's number. A hand-off its run left without an output ends
  with the run, in flight, and the next hand-off or the answer links
  to it; a tracker primed from an earlier process never saw that
  process's spans and links to none. A hold answered by a later
  decision no longer leaves the span reading held, and a decision
  after the run end that changes what the path reads for a pending
  call reaches a span of its own. A span that records an answer or a
  later state links to the hand-off as `follows_hand_off`, keeping
  `dispatched_again` for a hand-off, and starts no earlier than its
  run.
  `Call.InFlight` reports a call with a dispatch and no output that no
  later decision holds or answers, which is what the RFC now calls in
  flight. `Call.Held` reads a hold after a dispatch as holding the
  call, where it used to read any call with a dispatch as not held;
  such a call's `State` is `CallHeld`, its `Dispatches` say it may
  have run, and `ComputeReason` reads the run `input_required`. (#99)
- **`answer`, a verdict for a call answered without running again.**
  `VerdictAnswer` ends a call that may already have run with an output
  the harness wrote, and its `by` and `reason` say who answered and
  why; neither `proceed` nor `reject` could say it honestly, so who
  answered an ambiguous call after a crash went unrecorded.
  `Call.Answered` reports one. An answer whose output the record
  stopped before reads as the new `CallAnswered` state, not in flight:
  the harness that continues writes the output and nothing else.
  Only the output may follow an answer: `Append` refuses a dispatch or
  any decision after one with `ErrCallAnswered`, an answer to a call
  that has its output with `ErrCallCompleted`, and, in a session whose
  header promises dispatch records, an answer to a call with no
  dispatch with `ErrAnswerNotDispatched`; `VerifyRecords` reports each
  in a file. otel ends the call's span with the state `answered`, at
  its run's end too when the output is owed, and not as an error.
  (#100)
- **A trigger keeps its own members.** `Trigger.Unknown`, encoded
  inline beside kind, ref and source, with `SetMember`, `Clone` and
  `Equal`, so a queued firing keeps when it was due and which attempt
  it is, and `Drain` copies them to the item. A run start's trigger
  with members of its own is now typed rather than kept whole in the
  entry's unknown members. `Trigger` holds a map, so `==` on it no
  longer compiles; use `Equal`. (#101)
- `testdata/sessions/replay.jsonl` is the 0.8 conformance fixture: a
  crash with two calls in flight, one run again under its key and one
  answered, omitted parts in force across a delta and a compaction and
  cleared by `[]`, and a queued firing drained with its own members,
  every run end and request hash verified.

## v0.0.10 - 2026-09-29

- **RFC 0001 draft 0.7; the library writes `agentsession/0.7`.**
  Additive: two optional members and one paragraph. A 0.5 or 0.6 file
  reads as it stands, with nothing rehashed; v0.0.9 refuses a 0.7 file,
  as a 0.x reader refuses a later minor. As with 0.6, the typed field
  of a new member is filled only from a member that decodes into it,
  and an earlier file's member of the same name in any other form is
  kept as written.
- **A run of unchanged instruction parts costs one element.** A delta
  named every unchanged part by its id, source and hash, about 130
  bytes a part, so a 3 byte patch to a memory block of 126 short facts
  wrote 17 KB, and the saving over the joined string shrank as the
  memory grew. `InstructionsDelta` now writes `{"keep":n}` for each run
  of parts that are unchanged and in the order they are in force, and
  leaves `source` off a part it names by hash, which the reader already
  inherited. The same patch is 427 bytes. `keep` counts from a cursor
  into the parts in force: naming a part in force moves the cursor to
  just after it, so a removal is a keep, the next part by hash and a
  keep, and an insertion is a keep, the new part and a keep. A keep
  that runs past the parts in force, or takes a part the delta names
  elsewhere, resolves as an unknown hash does: the `instructions`
  string beside it stands, and without one the request hash does not
  verify. So does a hash or keep over a part the path itself could not
  rebuild, which v0.0.9 turned into empty text, ignoring the string
  beside it; an element with neither an id nor a keep; and, in a
  compaction, parts the path could not rebuild, which the checkpoint
  now leaves out so that its `instructions` stand alone. A part with an
  id and neither text nor hash is empty text, as the writer spells
  one, and moves the cursor like any other part named; 0.6 called such
  a part unresolved, which the library never did. A delta over a part
  in force that is unresolved writes that part's text. `Append`
  refuses a keep that carries any other member, and a replacing config
  with a keep and no string. `InstructionPart.ID` is now `omitempty`,
  since a keep has none, and `InstructionPart.Unresolved` says whether
  a part in force has text the path could rebuild. (#94)
- **`attempts` on a response, and `llm_call_count` from it.** The
  exporter wrote `llm_call_count: 1` on every step, so a benchmark
  against a rate-limited provider read it as slow rather than flaky.
  `ResponseEntry.Attempts` records the calls a response took when the
  failed ones were retried without an entry of their own, `Calls`
  reads it with absent as one, the ATIF step carries it, and `show`
  prints it. `Append` refuses a negative count. The format carries the
  count rather than the exporter counting another project's custom
  entries; agentturn's half is to write it from its retry loop
  (agentturn#117). (#93)
- **A workspace holds its own host and instance.** The library told a
  writer to put a container's host beside `workspace`, where the
  substitution rule does not look, so a move to another host or a
  restart from the same image read as the same workspace. `Workspace`
  now has `Unknown`, encoded inline and kept on rewrite, and
  `SetMember` to set one; `SetWorkspace` returns the workspace it
  sets. `SameWorkspace` applies the substitution rule, every member
  compared. RFC 0001 says the members that tell one file system from
  another go inside `workspace`, and that members are compared in
  their canonical form. A key in another case, such as `Kind`, is a
  member of its own rather than read as `kind`, and `kind` is written
  only when set, so a workspace without one, which v0.0.9 refused on
  read, reads as written. The OpenTelemetry env event carries
  `workspace.host` and `workspace.instance` beside `workspace.kind` and
  `workspace.ref` when the workspace holds them as strings. (#95)
- `testdata/sessions/parts.jsonl` is the 0.7 conformance fixture:
  deltas that keep runs, a response that took retries, and a workspace
  with its host and instance followed by a restart onto another
  instance, every request hash verified.

## v0.0.9 - 2026-09-28

- **A member nested inside an object the library types is kept and
  hashed as read.** A reader computed an entry's id from its own
  re-encoding, so a member such as `host` inside `workspace`, which RFC
  0001 invites, was dropped on rewrite, and a file another writer
  hashed correctly was refused as corrupt while an edit to such a member
  went unnoticed. A member the line holds more of than the typed fields
  encode, a nested member they do not define or a zero value they omit,
  is now remembered at decode and grafted back onto what the fields hold
  when the entry is written: onto an object member the caller left in
  place, and onto an array element that still encodes as it did at
  read, matched where it was first and otherwise to the one element it
  still equals, so sorting `parents` keeps each reference's extras and a
  changed element takes none unless the change makes it equal to one
  that was removed. Equal elements that differ only in their extras
  cannot be told apart once one is removed. A null a payload type adds
  where the line has nothing reads as the same line; another zero value
  it adds does not, so a function tool written without `description`,
  which openresponses encodes as `""`, is refused as it was before and
  cannot carry a nested extra. A key in
  another case, such as `CWD` beside `cwd`, is a member the format does
  not define: Go's decoder would read it as the member it resembles, so
  such a line is decoded again without it and keeps it as unknown. A
  required member left out or a value the reader does not reproduce is
  refused as before. The RFC says preservation holds at every depth.
  `Read` canonicalises the typed encoding once, and a line that equals
  it, as a canonical line the typed fields hold whole does, is hashed as
  it stands without being decoded and re-encoded again, so reading is
  faster than before: about a fifth in the read benchmark. A line with
  members kept as read takes the slower comparison. (#89)
- **Who closes a run left open.** A rewind into a run leaves it open on
  the new path, as a crash leaves one open at the leaf; RFC 0001 now
  says the writer that continues such a path closes the run before
  appending anything else, `interrupted` after a rewind and `error`
  after a cut, and drops the sentence that a branch closes the
  open run, which held only for a branch to before the run's start. The
  loop owns the decision; `Branch`, `SummarizeBranch` and `EndRun` say
  when to write it. (#86; the entry is agentturn's to write, from
  `Rebase` and from `Resume`, which agentturn#120 tracks.)
- The member round-trip guard compares values as well as keys, fills
  slices with two elements, and walks the table `UnmarshalEntry` now
  decodes through, so a new core type is covered without being listed.
  (#50)
- **RFC 0001 draft 0.6; the library writes `agentsession/0.6`.**
  Additive: three optional members and three paragraphs. A 0.5 file
  reads as it stands, with nothing rehashed and no `legacy_id`, and its
  header takes the current format; v0.0.8 refuses a 0.6 file, as a 0.x
  reader refuses a later minor. A 0.5 file was free to hold `trigger` or
  `call_id` in any form while the names were undefined, so the typed
  field is filled only from a member that decodes into it; any other
  form stays in `Unknown` as written, and what the field cannot hold of
  a member it does take is written back as read (see #89 below), so the
  entry's hash still verifies.
  - `RunEntry.Trigger`: a run start carries the `Trigger` a `queued`
    entry already had, beside `Ref`, which is unchanged. A due time or
    an attempt goes in the run entry's own unknown members. The ATIF
    run record carries it as `trigger_parts`, since `trigger` there has
    always been the start's `ref`; OTel adds
    `agentsession.run.trigger.{kind,ref,source}`. (#82; the recorder
    half, writing it from the loop's trigger, is agentturn's.)
  - `CustomEntry.CallID`: the call a record belongs to, since a record's
    position cannot say which call of a parallel batch wrote it. The
    ATIF `custom` record carries it. (#87; the recorder half, filling it
    from `agenttool.CallFrom`, is agentturn's.)
  - A `proceed` no longer promises a `dispatch`: an approval that an
    abort or a later refusal overtook stays as written. `Call.State`
    and `VerifyRecords` already read it that way; tests now pin it.
    (#78, settling agentturn #105's open question.)
  - `env`: a later entry with a different `workspace` is a
    substitution, and a reader that holds the environment fixed treats
    the path from it on as unverifiable. Text only. (#88)
- **Every store honours a header's `base` at `Create`.** `MemoryStore`,
  `jsonl` and `sqlite` accepted a header with a base and refused the
  session's first append, and a jsonl file written that way could not
  be read back. `Create` now forks the session holding the base, the one
  `parent_session` names when it holds it and any other otherwise, and
  writes the prefix after the header, as `cas` already did; a base the
  store does not hold (`ErrNoEntry`), a `leaf` label or a media form
  other than the origin's is refused by `Create`, as is a prefix that
  could not stand as a file of its own: one holding an entry that
  converges an entry of the origin off the path (`ErrBadConvergence`),
  or an entry a migration could not rewrite (`ErrUnresolvedMigration`).
  The fork takes the origin's payload profile. The origin is read,
  never claimed or written. The jsonl store writes a new session's
  header and prefix to a temporary file and links it into place, so a
  crash cannot leave a fork whose prefix was cut short. `storetest` holds every store to it. The
  sqlite store gains an index on `entries(id)`. (#79, #84, #85; the
  sqlite store had the same defect. agentturn#118, `session.Start` on a
  forked header, can now build on it.)
- `Fork` keeps a `parent_session` the caller named, since RFC 0002 makes
  it provenance a header may point at either the origin or the session
  that owns the base, and refuses a `media` other than the origin's.
- `Session.Resolve` returns the entry an ID names, or the one whose
  `legacy_id` it is, so a report written before a file was migrated
  still finds its targets. `export.At` and the CLI's `-leaf` accept
  such an ID, and the document is built at and named by the entry's
  current ID; `Entry` stays strict, since `Append` checks a parent with
  it. (#80)
- `export.At` carries the outcomes below the entry it ends at that
  target its path, in `Trajectory.Outcomes`, so the document a score
  names says how it scored; steps and totals do not count them. (#81)

## v0.0.8 - 2026-09-28

- **RFC 0001 draft 0.5 is implemented and the library writes
  `agentsession/0.5`.** An entry's `id` is now the hash of its envelope
  — `type`, `parent`, `parents` when non-empty, `ts` and the hash of its
  body — so `Append` computes it and refuses an id a caller set that
  does not match (`ErrBadID`), a reader verifies every line and reports
  one that fails, and `EntryBase.ContentHash` gives the body's own hash.
  `ts` has one spelling, UTC with at most nine fractional digits, which
  `Append` converts a caller's time to and `Read` refuses any other
  form of. Every hashed member must be I-JSON by the exactness rule;
  `Append` refuses a body that is not, and the envelope's names are
  reserved in a body (`ErrReservedMember`). `Write` emits canonical
  lines, since preservation is of members and not bytes. Breaking for
  any caller that chose entry IDs.
- **Migration.** A 0.4 or earlier file reads by migrating in memory:
  every entry is rehashed with its references rewritten, keeps its old
  id in `EntryBase.LegacyID`, and takes the one `ts` spelling. A file
  holding an extension entry cannot be written back as 0.5, since the
  reader cannot rewrite what such an entry names (`Session.Migrated`,
  `ErrUnresolvedMigration`). A repeated id in a file is one entry,
  reported by `Session.Repeated`.
- **Leaf rule.** An append under the leaf makes the entry the leaf; an
  append elsewhere is a branch and the leaf does not move. A `leaf`
  label moves the leaf to its target wherever the label sits, when the
  target is one the leaf may rest on; the leaf never rests on a label,
  and a label it cannot honour is not in force on resume either.
  Appending an entry the session already holds is a no-op that returns
  its id.
- **Sessions with a base.** `Header.Base` names the entry another
  session's file this one continues from, `Fork` makes such a session
  in memory, and its file opens with the prefix; own entries hang from
  the base or from each other, and `Session.Prefix` tells the two apart.
  `Header.Redacted` marks a file whose hashes were recomputed over
  redacted bodies.
- **Context hash.** `Session.ContextHash` computes RFC 0002's cache key
  at an entry: incremental over the type and content hash of the
  entries that carry context, with per-run provenance members removed
  and a compaction's `first_kept` substituted.
- The CLI shows entry ids abbreviated to twelve hex characters, as git
  shows a commit, and `-leaf` resolves a full id, a unique prefix or a
  migrated entry's legacy id. ATIF documents are named by the leaf's
  digest without its `sha256:` prefix, since a colon is not a legal
  file name everywhere.
- **Writer-side normalisation.** `Append` rewrites a body that fails
  the I-JSON test rather than refusing it, as the format has a writer
  do: a whole number outside binary64 is rounded and written
  canonically, a lone surrogate escape becomes U+FFFD, a string that is
  not valid UTF-8 has each invalid byte replaced, and each change is
  recorded in the entry's `normalised` with its pointer and original
  source text, or its bytes in base64 when there was no valid text. The
  rewrite is what the caller's entry holds afterwards, so what is hashed
  and written is what a reader sees. A Go string that is not valid
  UTF-8, which the marshaller would otherwise repair silently, is
  repaired in place and recorded the same way. `NormaliseJSON` is the
  same rewrite over arbitrary bytes, for a harness that wants the
  record of a lone surrogate Go's decoder would otherwise repair
  silently before the entry exists. A repeated member name and a number
  that is not finite in binary64 are still refused, as is a
  `Normalised` element a caller set without a pointer or with both or
  neither of `Was` and `Raw` (`ErrBadNormalisation`); a caller's list
  is sorted on append. The `normalised` fixture carries 9007199254740993
  in three spellings and once in a member the profile types as a
  number, a lone surrogate with its `was`, and invalid UTF-8 with its
  `raw`.
- **The whole-number rule admits the canonical rendering of a double.**
  The RFC now says so: a whole number is I-JSON when binary64 holds it
  exactly or when it is the exact value of the canonical rendering of
  the nearest double. Canonical form is ECMAScript's, which pads the
  shortest digits with zeros below 10^21, so from 2^53 it writes many
  representable whole numbers, 2^60 as 1152921504606847000, as a whole
  number no double holds; under the old rule `Write` produced a line
  `Read` refused for any of them, and a 64-bit id could not be
  normalised at all, since its rounding failed the same test. The RFC
  also now fixes the substitution for invalid UTF-8 at one U+FFFD per
  maximal subpart (Unicode §3.9), which is what other languages'
  decoders do, says an out-of-bound integer is rounded wherever the
  profile does not type the member as a string, and says `was` and
  `raw` hold a string's quotes.
- export: a config entry inside the kept window after a compaction
  applies to the window alone. A step there shows the model and effort
  the call ran under, taken from the path, and a step after the
  compaction the checkpoint's then later deltas; the step's price and
  the path totals now agree for a response that names no model.
- otel's tests read their fixtures from the module's own `testdata`, so
  they run from the published module; the copies are generated with the
  root fixtures and a root test keeps them in step.
- The session fixtures under `testdata/sessions` are generated from the
  0.4 sources now kept under `testdata/sessions/v0.4`, and carry
  `legacy_id`; see CLAUDE.md.
- **New package `cas`: the content-addressed store of RFC 0002**, on a
  filesystem, laid out as git lays out a repository. An entry is two
  objects, its body under the content hash and its envelope under the
  id, so a body shared by many entries is held once and a fork stores
  nothing until it appends. A session is a directory with its header, an
  append-only log of entry hashes, a `HEAD` file and a record or mirror
  mark. `Append` writes the objects first, idempotently, then one
  journal record, which is the commit point and is fsynced, then the
  log line and the head; `Open` replays the journal's tail so a crash
  between the commit and the indexes loses nothing acknowledged.
  `Create` with `Header.Base` makes a fork whose prefix is the origin's
  shared objects. `SetHead` is the compare-and-swap of the head, with
  `ErrHeadMoved` when it is not where the caller thought; an append
  elsewhere than the head is a branch that moves nothing, and a `leaf`
  label moves the head to its target. `Project` writes the RFC 0001 file
  with a synthetic marker only when the resume rule would miss the head;
  `Import` reads one as a mirror unless told it is the record, verifies
  every line, refuses a redacted header and discards the marker; a
  mirror refuses local writes until `DeclareRecord`. `Sweep` removes
  what no log or prefix needs, following references down, and leaves a
  temporary file a writer may be about to rename. `Write` is `Append`
  reporting what happened, as the format asks: continued, branched,
  held, leaf moved or leaf not moved. A session ID or a hash that cannot
  be a path is refused (`ErrBadName`), a synthetic marker appended as an
  entry is refused (`ErrSynthetic`), and every rename or creation is
  followed by an fsync of its directory. Several processes share a
  store on one machine: each session is held by one at a time through
  `flock`, which the kernel drops when the holder exits, so there is no
  stale lock to detect; the journal is shared and never truncated by a
  reader, a record a crash cut short is skipped and the records after
  it still count, and recovery is per session by the process that holds
  it. `Sweep` works from the journal, so an acknowledged append whose
  log line never reached disk is kept, and it spares every object
  younger than a grace period the caller gives, as git spares a young
  loose object, so it needs no lock on writers and runs alongside live
  sessions; an object a new append finds already stored is freshened, as
  git freshens a loose object, and a fork's prefix is freshened when the
  fork is made, so neither can be swept between the write and the record
  that names it. A grace of zero is safe only with no writer active.
  Lock files live under `locks/` and are never unlinked, so a holder is
  never left locking an inode a delete removed. A network filesystem is
  not supported, since `O_APPEND` is not atomic across NFS clients. A session changed behind the store's
  back, by an append made on it directly or a leaf moved to an entry
  never committed, is refused (`ErrModified`). An index write that
  fails after the journal commit does not fail the append, which is
  durable; the next open repairs the index, and nothing after the commit
  point turns a durable append into a reported failure. Media blobs are
  content objects: `PutBlob` stores one under its hash, `Blob` reads it,
  the sweep follows a content's `sidecar:` references to keep them, and
  `ProjectDir` writes a sidecar session's blobs beside its file; an
  append naming a blob the store does not hold is accepted and reported
  in `Result.Unresolved`. The sweep holds the store's lock per object
  only, around a second stat and the remove, and a writer's shared lock
  is taken without blocking and retried until its context ends, so a
  writer never waits longer than one removal. `Result.Reopen` tells a
  caller that a durable append could not be applied to its session and
  it should open the session again. One session whose files cannot be
  read is reported at its own `Open` and hides no other. It runs the
  store conformance suite.
- A 0.x file of a later minor than this reader's is refused, since the
  0.x series is exempt from the rule that a reader reads every minor of
  its major. A migration reports a reference it cannot rewrite, into
  another session or to an id not seen earlier, and such a file is not
  re-emitted. A `ts` spelled with second 60 in an earlier file migrates
  as 59 with the same fraction. `ErrDuplicateEntry` is gone; nothing
  returned it. Exchange between stores, media sidecars and
  the SQLite relayout are not in this change.
- `Session.Prepare` and `Session.Commit` split `Append` into the part
  that computes an entry's hashes and outcome without adding it and the
  part that adds it, so a store can write and commit before anything is
  visible in memory. `Read` checks every line as written, before the
  decoder can repair a repeated member, a lone surrogate or invalid
  UTF-8; `ValidHash` says what a hash string may be.

- **Breaking for writers.** `Append` now refuses an item entry holding
  an `openresponses.ItemReference`. RFC 0001 gains the **ingress** rule
  — an entry receiving material from outside the session carries it
  materialised, and a reference to where it came from never stands in
  for it — and an item reference is the one shape that could satisfy
  every other rule and still not say what the model was sent. The
  format had already declined that dependency on the request side,
  which is built with `store: false` and no `previous_response_id`;
  this closes the same door on the payload side. Reading is unchanged:
  a file carrying one loads, projects and round-trips byte for byte,
  because such a file is incomplete rather than malformed.
- The RFC also gains the matching writing-discipline rule: per-run
  content a harness injects — a timestamp, a session ID — belongs in
  an `env` or record entry rather than in the request, where it
  rewrites `request_hash` every run and costs the prefix a provider had
  cached. `request_hash` itself is calibrated: it identifies a request
  and is not a token-exact prefix, so equal hashes imply equal leading
  tokens only where a provider's template, tool-schema serialisation
  and tokenizer are deterministic.
- The ATIF export no longer guesses which of a subagent's leaves
  answered a call. A `link` names the child session and is written when
  the call is dispatched, before the child has a point to name; the
  output entry's `parents` names the leaf the answer was taken from,
  which is the first moment the parent knows it. Where the record says,
  the export follows it: the embedded subagent trajectory is that path,
  `trajectory_id` names it, and `extra.child_leaf` records that the
  document rests on the record. Where it does not, the projection picks
  the child's main path as before, and the absence of `child_leaf` is
  what says the document turned on that choice.
- A record naming a leaf the export cannot resolve embeds nothing,
  rather than putting a different path of the child in its place.
  `trajectory_id` still names what the record said, so the reference is
  precise even when the child is not loadable.
- `Call.From` returns what a call's output entry converged, so a
  consumer can read the same fact without walking `parents` by hand.
- RFC 0001 draft 0.4 is implemented and the library writes
  `agentsession/0.4`; 0.3, 0.2 and 0.1 files read unchanged. An entry
  may now carry `parents`, further predecessors it converges: the leaf
  of the subagent session that answered a call, a branch merged back,
  several workers joined at once. `EntryBase.Parents` holds them as
  `EntryRef` values, each naming an `entry` and optionally the
  `session` it is in, since a bare entry ID is unique only within a
  file.
- `parents` is provenance and nothing else. It is not walked when
  building a context, so `Path`, `ContextAt` and every path-derived
  query follow `parent` alone, and a 0.3 reader given a 0.4 file
  rebuilds the same request byte for byte — which is what keeps this a
  minor version. That is now measured rather than asserted: the
  round-trip fixture is read twice, once with its `parents` members
  stripped, and the rebuilt request hashes must match at every leaf.
- `Session.Append` sorts an entry's `Parents` by session then entry, as
  the format requires of a writer, so a file does not depend on the
  order the workers happened to finish in. A file that arrives unsorted
  is written back as it came; sorting is a rule for writers.
- `Append` and `Read` both reject a convergence that breaks the
  format's rules, with the new `ErrBadConvergence`: a reference naming
  no entry, one naming the entry's own parent, one naming the same
  entry twice, and one into this session naming an entry that does not
  exist yet — which with `parent` is what makes the structure acyclic.
  A reference carrying this session's own ID is held to the same rules
  as one that leaves the session out. A reference into another session
  is checked for shape only; resolving it is a store's job.
- `agentsession show` marks an entry that converges others. The PARENT
  column is unchanged, because it is still the whole of an entry's line
  of descent.
- A leaf label now names the branch that is live rather than the entry
  the leaf is pinned at, so a session marked and then written on resumes
  where it was written to instead of rewinding to the mark. `Read`
  resolves the leaf to the newest entry in file order that descends from
  the mark and was appended after it; a mark nothing followed resolves
  to itself, and a file with no mark still resumes at its last line,
  which is now the degenerate case of one rule rather than a second
  rule. The mark carries both coordinates a log entry has — where it
  points in the tree and where it sits in the file — and only the first
  was being read (#55).
- That defect was not confined to context. Every path-derived query
  takes a leaf, so a reopen that rewound past the mark reported no
  pending call and no open run for work that was in flight; a
  `dispatch` is durable before the side effect it precedes, so a resume
  could fail to answer a call that may already have run. `PendingCalls`,
  `PendingQueued`, `Runs` and `OpenRun` all read correctly now.
- The change is in the reader, so a file already written resolves
  correctly without being rewritten, and `sqlite` inherits it by
  rebuilding the JSONL form and calling the same `Read`. The store
  conformance suite covers it, so every store is checked.
- One behaviour a caller may have relied on is gone: a mark can no
  longer pin the leaf at an entry its own branch has grown past.
  Nothing in the library could produce such a mark — `MarkLeaf` builds
  only from the current leaf — and the reserved label has always
  documented itself as naming the entry the next append should hang
  from. A durable pin would want its own label rather than an overload
  of this one.

## v0.0.7 - 2026-09-23

- `sqlite` and `otel` now require the root at exactly the version they
  are released at, rather than at the previous release, and carry a
  `replace` of the root pointing at the tree. Taking
  `agentsession/sqlite` alone now resolves the root commit it was built
  and tested against, instead of the one before it. Consumers ignore a
  `replace` in a dependency, so only the `require` reaches them; the
  published `go.sum` files no longer carry first-party entries. This is
  the shape OpenTelemetry-Go publishes.
- Requires `openresponses` v0.0.12, up from v0.0.10.

## v0.0.6 - 2026-09-21

- RFC 0001 is revised to draft 0.3 and the library writes
  `agentsession/0.3`; 0.2 and 0.1 files read unchanged. Context
  building now states how the request context of one response is
  found, since two implementations rebuild it: walking back from the
  response entry, an entry that is not an item is skipped, an item
  whose `response` names the response is output, and the walk stops at
  the first item naming another response or none. A reader identifies
  a response's output items by `response` and never by position; a
  writer SHOULD still keep them contiguous, so the envelope reads in
  the order it happened, and the RFC now says why rather than merely
  permitting both spellings. An entry another layer raises while a
  model call is in flight — a guard's verdict, a dispatch, a run
  boundary — is not an entry "for that model call", which the writing
  discipline previously left ambiguous (#40).
- `Session.RequestContext` follows that rule, so a custom or record
  entry written between two output items of one response no longer
  truncates the rebuilt request. A composed product that records a
  guard's verdict where the guard runs passes `verify` again; only the
  response's own item entries are removed from the path, and every
  other entry stays where it was (#40).

- New export `OutputEntries(path []Entry, resp *ResponseEntry)
  []*ItemEntry`, the rule for finding a response's own output items,
  over a path the caller already holds. `Session.RequestContext` calls
  it rather than keeping its own copy of the walk. The rule is
  implemented twice in the workspace — here, which excludes those
  entries from the rebuilt request, and in `agenteval`'s replay, which
  serves their items — with a comment rather than a compiler keeping
  the two in step. Exporting the selection is what lets the second
  reader drop its copy: it returns entries rather than items, because
  a reader that excludes them needs entry identity and items carry
  none, and it returns them in path order, not the backward order the
  walk runs in. The entries are the session's own, so a caller that
  serves their items to something that records must clone them. The
  RFC now states the two things a second implementation had to infer:
  a `response` with no `response_id` has no output items, and the
  order is normative.

- `CompactionEntry` gains `Pinned`, written as the optional `pinned`
  member: the items a fold kept verbatim from before `first_kept`.
  `BuildContext` places them immediately after `summary` and before
  the kept window, which is where the request that was sent had them,
  so a harness that holds an item out of a fold can record a
  `request_hash` it stands behind instead of recording none. Because
  `Context` carries them too, such a pin survives `Continue`,
  `Resume` and `Rebase` rather than being dropped at the fold. The
  ATIF projection carries them beside the fold's summary, since the
  entries they were copied from are before `first_kept` and so are not
  in the document. Additive: no file in existence carries the member,
  each pinned item is also an `item` entry on the path, and a reader
  that ignores it rebuilds a request short of those items rather than
  one that invents them. The RFC states the three rules a writer will
  otherwise get wrong: only an item carried by an `item` entry may be
  pinned, so a summary cannot be; the pins' order among themselves is
  the order the request carried them in; and only the last compaction
  on a path contributes items, so a later fold must restate a pin that
  is to survive it.

- **Fixed.** A `run` entry no longer drops the other phase's members
  when it is written back. The encoder writes one member list for a
  start and another for an end, and a file from elsewhere carrying
  `source` on an end, or `reason` or `pending` on a start, lost it
  silently: the member is declared on `RunEntry`, so the envelope rule
  did not preserve it in `Unknown` either. Those members are now
  written when set. Nothing this library builds sets them, so a
  well-formed entry is written exactly as before, byte for byte.

- **Breaking.** `Session.Verify` returns the new `ErrNoHash` for a
  response that recorded no request hash, where it returned nil. The
  two cases it could not tell apart — the rebuilt request hashed to
  the recorded value, and there was no recorded value to check — are
  now distinct, so a caller gating a build on `err == nil` is told
  when nothing was verified rather than passing. A caller that accepts
  unverified requests opts in with `errors.Is(err,
  agentsession.ErrNoHash)`. The recorder legitimately writes an empty
  hash whenever a layer edits the request outside the transcript — a
  transform that injects, a `BeforeModelCall` hook, a compaction whose
  folds were never reported — so a session in that state could pass a
  gate with nothing checked and nothing said. The CLI's `verify`
  output and exit code are unchanged: it already read `RequestHash`
  itself to draw the distinction the library would not provide.

- **Breaking.** `ComputeReason` takes the run's path as well as its
  segment, and reads the last response's own output items on the path
  to decide whether the model asked for a tool, so a run that starts
  between a function call and its response is not read as `done` while
  the call goes unanswered; `Run` carries the `Path` the segment ends, and the
  `stopped` step of the cascade reads it: a run that answers a call an
  earlier run's model call made and ends without calling the model
  again is `stopped`, not `aborted`. A refusal and a resume whose
  approved call terminates are both that shape, and a recorder that
  wrote what happened failed `Run.Verify` before. Passing the segment
  for both arguments, or a `Run` built by hand, reads as it did. The
  cascade's `aborted` step no longer catches a segment with no
  response; a sixth step does, so every segment still matches exactly
  one value. One consequence is deliberate: a call an earlier run left
  without an output keeps a later run from reading as `stopped` (#34).

- One `agentsession.ErrSessionLocked` in the root module for a session
  another process holds. `jsonl.ErrSessionLocked` and
  `sqlite.ErrSessionLocked` are that error, so a host written against
  the `Store` interface tells "another process has this session" from
  "the store is broken" without being told by its caller what its own
  store's errors mean. Matching either name still works; the message
  no longer carries the store's prefix (#41).
- `jsonl.WithReadOnly` and `sqlite.WithReadOnly` open a store that
  takes no lock or hold on the sessions it opens and refuses `Create`,
  `Append`, `Delete` and `Sync` with `agentsession.ErrReadOnly`, so
  `verify`, `show` and `export` work while the agent that owns the
  session is running. A read-only jsonl open reports a cut-short final
  line and leaves it in the file, since trimming it is a write. The
  CLI's `list` opens its store read-only; its other commands already
  read the file directly. `BreakLock` is refused too: a store that
  takes no lock has no business dropping another process's, and a
  read-only jsonl store does not create its root directory either. Two
  things it is not: a read-only sqlite store still creates or migrates
  the database's tables when it opens the file, which is what makes a
  database an earlier release wrote readable, and a session either
  store has opened is cached, so `Release` and a second `Open` are how
  a reader sees what has been appended since (#44).
- The sqlite store parses a holder's `since` and `heartbeat` before it
  decides what to do with the row, so the refusal an operator sees
  names when the holder took the session and when it last appended
  rather than year one, which read like a broken lock and invited
  breaking a live one (#43).

- The config entry records the instructions as parts, which is the
  round's one format change. `instructions_parts` is an ordered list
  of `{id, text, source}`, one per layer that writes the prompt: a
  delta carries the whole ordered list with the text of the parts that
  changed and `{id, hash}` for the parts that did not, and a part the
  list leaves out is removed. `instructions` remains valid and, where
  both are present, is the parts' texts joined with one blank line, a
  rule the RFC states so a writer and a reader agree; `Settings`
  derives it, so nothing downstream of the settings changes and the
  request hash is untouched. `Settings.InstructionsDelta` builds the
  delta from the parts in force and returns nil when nothing moved;
  `ConfigFromRequestParts` builds the full config on a root.
  `instructions_omitted` beside it records the parts a writer
  considered and left out, with a reason and a size, which is where
  `agentsmd.Result.Omitted` and a memory manifest go, and
  `Context.InstructionsOmitted` reads the last of them on a path. A 13
  byte edit to one of four parts now costs that part rather than the
  whole prompt: the composed study's 2,787 byte delta, and the memory
  study's 33,440 byte one, become the part that changed plus an id and
  a hash for each part that did not. A part named by a hash keeps the
  source it had, so a writer that clears or changes a part's source
  writes its text with it; a `Settings` never shares its parts with
  another or with the entry they came from; and where a part cannot be
  resolved, an `instructions` string written beside it stands, which a
  replacing delta must carry (#27).

- New record entry `queued`: the input a harness accepted before it
  could append it, a steer that joins the run in flight or a follow-up
  that waits for it, with the `trigger` that brought it in. The
  context algorithm ignores it, and the item entry that drains it
  carries `source`, the same trigger, and `queued_from` naming the
  queued entry, so two people steering one run are told apart and the
  record says why an item is there. `QueuedEntry`, `NewQueued`,
  `WithTrigger` and `Drain` write it; `Session.PendingQueued` and
  `Queued` list the inputs a harness still owes the conversation,
  which is the durable inbox a gateway that answers 202 drains on
  resume, and a run end closes one. The header's `records` may promise
  `queued`. `ItemEntry.Source` also stands alone, for any item a
  person or another system sent (#42).

- `export.Options.Cost` is asked once per model call rather than once
  for the step and again for the totals, so a price source that counts
  or charges for what it is asked is not double counted.
- The ATIF export tells what a run cost from what a document shows.
  `final_metrics` now totals every model call on the path, including
  the ones a compaction folded out of the document, `total_steps`
  counts the steps the document holds plus the calls it does not
  show, and a line in `notes` says so, which is what ATIF asks of a
  `total_steps` that is not the number of steps. A run that folded
  seven times reported the cost of the three calls that survived
  (#36).
- **Breaking.** `extra.run` in an exported document is a list, on a
  step and at the root. A run that produces no step, which is what a
  refusal on resume is, had its record replaced by the next run's and
  vanished from the document; a list keeps every record and gives a
  reader an order where several land in one place (#37).
- `export.Options.ModelName` overrides the model name the document
  reports, in `agent.model_name` and on every agent step, without
  touching the model the request was sent with, for a consumer that
  derives a provider by splitting the name on a slash. Costs are still
  priced by the model that was sent (#38).
- `export.At(s, entryID)` builds the trajectory of the path that ends
  at any entry, not only at a leaf, with the same `PreferredOver`,
  `AbandonedAt` and `Main` treatment; the entry it ends at is not read
  as a fork, since what was appended below it is not a branch this
  path abandoned; `Trajectories` is it over each
  leaf. A judge that appends an outcome moves the leaf, and the
  document a score names can now be built again from the entry the
  score targets. `Trajectory` gains `Path`, the root-first path before
  compaction, which the totals are taken over (#39).

- `agentsession show` renders a custom entry as its namespace and the
  size of its data, and an extension entry as its type and size, in
  place of the "(unknown entry type)" that four policy verdicts used
  to print as four identical lines; `-v` prints the data itself. Every
  core entry type now has a case, which a test holds it to (#35).

## v0.0.5 - 2026-09-20

- RFC 0001 is revised to draft 0.2. The summary now defines a session as
  two kinds of entry, context and record, and the core types section
  states the test for admitting a core type. Three record entries are
  added: `run` (source and end reason), `dispatch` (a call handed to its
  tool) and `decision` (a call's fate, any rewritten arguments and,
  optionally, who decided it). Run end reasons and decision verdicts are
  defined as shapes of the path a reader can recompute, so they belong
  to the format rather than to one harness, and the reasons form a
  first-match cascade with `error` and `interrupted` as the two values a
  writer adds; how an input arrived and who decided a call are a
  harness's own detail. The header gains `records`, the record types
  whose absence a reader may take as the event not having happened, so a
  converter over a log with no tool-start record does not assert that a
  call never ran; such entries are durable before the side effect they
  precede. Members of a core entry the RFC does not define are
  preserved. `outcome` gains `pass`, an `eval` kind, an unbounded
  `score` and a `target` that is an entry ID by rule; `env` gains
  `workspace`, a kind and one reference; the header also gains
  `spawned_by` and derived subsession IDs; `link` is written at
  dispatch; entry order, not `ts`, is the ordering. Instructions as
  parts, a durable leaf and a source on queued input are held as open
  questions. Specification only; the library follows in a later release
  (#15, #16, #17, #21, #24, #27, #28).
- The library implements draft 0.2 and writes `agentsession/0.2`; 0.1
  files read unchanged. New entry types `RunEntry`, `DispatchEntry` and
  `DecisionEntry` with their constants and constructors;
  `OutcomeEntry.Pass` and `OutcomeEval`; `EnvEntry.Workspace` and
  `SetWorkspace`; `Header.Records`, `Header.SpawnedBy`,
  `Header.HasRecord` and `AllRecords`; `SubsessionID`, the UUIDv5
  derivation the RFC recommends. `Calls`, `Session.Calls` and
  `Session.PendingCalls` collect each function call with its decisions,
  dispatch and output, and `Call.State` reads the header's records to
  say whether a missing dispatch means never started or unknown. `Runs`,
  `Session.Runs`, `Session.OpenRun` and `Session.EndRun` partition a
  path into run segments and build the end entry with its pending list;
  `ComputeReason` is the RFC's cascade and `Run.Verify` checks a written
  reason against it. `Session.VerifyRecords` checks run ends, forbids a
  dispatch after a reject and, when the header promises dispatches,
  requires one on every call that ran; `Session.Append` refuses a
  dispatch for a rejected call with `ErrCallRejected`. The jsonl store's
  `SyncOnResponse` now also syncs function call outputs and any record
  entry the header names, as the format requires. The ATIF export
  carries a run's source, trigger, reason, cause and pending calls under
  `run` on the first step of its segment and a call's decisions and
  dispatch under `calls` on the agent step that produced it.
  `agentsession verify` runs the record checks on every leaf, and `show`
  renders the new entries and header members.

- The ATIF export passes every entry's unknown members through to the
  document, as the store already did on a round trip; a config entry's
  ride under `config_extensions` (#29).
- `jsonl.WithStaleLockReport` tells a host when Create or Open takes
  over the lock of a process on this host that no longer runs, the only
  durable sign of a crash between two appends (#26).
- The leaf is durable: appending `Session.MarkLeaf`, a label entry
  carrying `LeafLabel`, keeps the leaf at its target and `Read` restores
  it from the last such label, so a branch survives a restart. A null
  label on the target clears it (#24).
- The sqlite store returns `ErrConcurrentWriter` when another process
  appended since it loaded a session, and refuses the session until
  `Release`, instead of reloading and re-parenting under a leaf the
  agent never saw (#18, the floor; a cross-process lock can follow).
- The ATIF export counts a compaction's or branch summary's usage under
  the step's `usage`, prices it under `cost_usd` when a price source is
  given, and adds both to the totals; a compacting agent no longer
  under-reports (#20).
- `atif.Validate` enforces Harbor's closed sets: four image media types,
  eight audio types with aliases normalised as Harbor normalises them
  (`atif.NormalizeAudioMediaType`), nine schema versions
  (`atif.SchemaVersions`), and the timestamp forms Harbor accepts, naive
  times and bare dates included. `atif.Parse` stays lenient on the
  schema version. The exporter emits one of the four image types or
  degrades the part to a text placeholder (#23).
- `export.NoPassthrough` strips the raw items from a document for a
  judge or a publication; `Items` then reports `ErrNoRawItems` (#22,
  first half).
- New nested module `otel`, the RFC's OpenTelemetry projection:
  `otel.Export` replays a session as spans with the entries' own
  timestamps, and `otel.Wrap` decorates a store so a live harness emits
  the same spans as it appends, resumes included. Session, run,
  inference and tool spans carry `session.id` and the entry ID; a tool
  span links the inference that produced it, an inference span links the
  previous turn's, and the first span after a branch links the branched-
  from entry when its span is known.

- `Continue` rolls a session over into a successor in the format's
  order: a new session with `parent_session`, a full config from the old
  leaf's settings, the summary, the display name, and a `continued_in`
  link on the old session. `Session.SupersededBy`,
  `Summary.SupersededBy` and `ListFilter.Current` let a listing show the
  successor rather than the session it retired, in every store;
  `agentsession list -current` does the same (#19).
- The sqlite store holds each open session in a `holders` table, so a
  second process gets `ErrSessionLocked` naming the holder instead of
  interleaving entries. A hold left by a dead process on this host is
  taken over and reported through `sqlite.WithStaleLockReport`;
  `LockHolder` and `BreakLock` mirror the jsonl store's; an append after
  a broken hold fails with `ErrSessionLocked` and refuses the session
  until `Release` (#18). `sqlite.Open` takes options.
- `export.ItemsFrom` rebuilds a conversation from a document's declared
  fields alone, so a document from any producer loads; its doc comment
  lists what is lost (#22).

## v0.0.4 - 2026-09-19

- `Context.ItemEntries` is aligned with `Context.Items`: the entry that
  contributed each item, so an index into the request input maps back
  to an entry without counting item entries by hand.
  `Session.CompactFrom(first, summary)` and
  `Session.CompactKeeping(kept, summary)` build a compaction from an
  item index or a kept count; both refuse to keep an earlier
  compaction's summary, which the context algorithm drops once a later
  compaction is on the path (#14).

## v0.0.3 - 2026-09-19

- The RFC now specifies the `config` checkpoint a `compaction` carries:
  the `Settings` shape with `tools` as the full list in force and
  `extra` as the merged passthrough map after null deletions (#13).
- `Session` stamps the header's `created_at` and each appended entry's
  `ts` in UTC, so a file written across a timezone change carries one
  offset. Timestamps the caller supplies are kept as given (#9).
- `jsonl`: each open session is guarded by an advisory lock file,
  `<file>.lock`, recording the holder's PID and host. A second process
  that opens, appends to or deletes the session gets
  `jsonl.ErrSessionLocked` instead of interleaving lines. `Release`,
  `Delete` and `Close` drop the lock; a lock left by a process on the
  same host that no longer runs is taken over; `LockHolder` reports the
  holder and `BreakLock` clears a lock from any other holder (#6).
- `cmd/agentsession`: a command over session files. `show` prints the
  entries in file order with forks, leaves and labels marked, then the
  context at the leaf or at `-leaf`; `verify` rebuilds every request
  and checks its hash, exiting 1 on a mismatch or a truncated final
  line; `export` writes ATIF documents for every leaf with `-secret`,
  `-redact-home` and `-redact-env` redaction; `list` prints a jsonl
  store's sessions. Standard library only, so the root module's
  dependency rule holds (#7).
- `Summary.Name` carries the session's display name, and
  `ListFilter.WithNames` asks for it. The in-memory store always fills
  it; `sqlite` keeps a `name` column current on info appends and
  migrates a database from v0.0.2 on open; `jsonl` scans each file's
  entries only when asked, so the header-only listing stays the cheap
  default. The `list` command shows it (#4).
- `ConfigEntry.SetExtra` and `ClearExtra` write a passthrough request
  member, or the null that removes it on replay, without touching raw
  JSON; `Settings.ExtraValue` decodes one back (#8).
- `export.Trajectories` takes `Preference` functions that decide which
  child of a fork was continued: `PreferCurrentLeaf`, `PreferLabel`,
  `PreferScore` (highest-scored outcome), with `PreferLatest`, the
  previous rule, as the fallback. `Options.Preferences` applies them to
  embedded subsessions; the `export` command takes `-prefer` (#11).
- `Read` and `UnmarshalEntry` split each line into its members once
  and decode the envelope, the unknown-member check and item bodies
  from the split, instead of parsing the line up to four times.
  `BenchmarkRead` measures it: sessions of 100 KB tool outputs read
  about twice as fast, sessions of short lines about half again (#10).

## v0.0.2 - 2026-09-19

- One version per repository. The `sqlite` module's `go.mod` requires
  the released root next to a `replace` that builds against the tree,
  so `go get` works for consumers and the checkout needs no workspace.
  `make release VERSION=` sets the requirement, dates the changelog,
  and tags the root and `sqlite` at one commit; the release workflow
  publishes nested tags too.
- `make check` now includes `tidy-check`, which fails when `go mod tidy`
  would change any module's `go.mod` or `go.sum`; CI uses the same target.

## v0.0.1 - 2026-09-19

- Initial implementation of the Agent Session Format (`agentsession/0.1`)
  over Open Responses items: the header and every core entry type, with
  unknown entry types, namespaced items, unknown members on known
  entries and unknown header fields preserved byte for byte.
- `Session`: the in-memory tree with leaf operations, in-place
  branching, multiple roots, labels and names.
- `Read` and `Write` for the JSONL form; a truncated final line loads
  and is reported through `Session.Truncated`.
- The context algorithm (`Session.ContextAt`, `BuildContext`) with
  config replay, `replace`, tool add/remove and compaction; golden
  fixtures under `testdata/context`.
- `RequestHash` and `HashRequestJSON`: RFC 8785 canonical JSON and
  SHA-256, with golden vectors in `testdata/hash/vectors.json` for other
  implementations; `Session.Verify` checks stored hashes.
- `Store` interface, `MemoryStore`, and the `jsonl` file store with a
  sync policy, `<root>/<project-key>/<created-at>_<id>.jsonl` layout
  and crash recovery. The `storetest` package is the shared suite.
- Helpers for `env`, `outcome`, `link` and `label` entries, including
  file hashing and reading the git revision without a git binary.
- `RecordResponse` writes one model call (output items and the response
  entry with the request hash) and `ConfigFromRequest` builds the full
  initial config from a request. `Session.Compact` and
  `Session.SummarizeBranch` build compaction and branch summary entries
  with the checkpoint filled in.
- `sqlite`: a SQLite store as a nested module over `modernc.org/sqlite`,
  passing the same suite.
- `atif`: Go types for ATIF v1.8 with unknown-member passthrough and a
  validator mirroring Harbor's.
- `export`: trajectories per leaf with preference-pair marking, `ToATIF`
  with lossless extras, subsession embedding, redactors for secrets,
  home paths and environment snapshots, and `WriteATIF` which spills
  inline media beside the documents. A session's current path is its
  main trajectory, written as `<session-id>.json`, which is where an
  unresolved subsession reference points.
