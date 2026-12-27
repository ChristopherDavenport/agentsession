package agentsession

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ChristopherDavenport/agentsession/internal/jsonx"
	"github.com/ChristopherDavenport/openresponses"
)

// Format is the session format version this package writes.
const Format = "agentsession/0.28"

// FormatMajor is the major version of the format this package reads.
// Any minor version of it is accepted; files are migrated in memory.
const FormatMajor = 0

// Payload is the payload profile this package writes: Open Responses
// items at the specification version openresponses targets.
const Payload = "openresponses/" + openresponses.SpecVersion

// Media storage modes named by the header.
const (
	MediaInline  = "inline"
	MediaSidecar = "sidecar"
)

// mediaForm is the media mode a header's media member means: absent is
// inline.
func mediaForm(m string) string {
	if m == "" {
		return MediaInline
	}
	return m
}

// ErrUnsupportedFormat is returned when a header names a format this
// package cannot read.
var ErrUnsupportedFormat = errors.New("agentsession: unsupported format")

// Header is the first line of a session file. It is not part of the
// tree. Unknown fields decode into Extra and are written back, as the
// format requires of any tool that rewrites a file.
type Header struct {
	Format    string    `json:"format"`
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Payload   string    `json:"payload"`
	Harness   *Harness  `json:"harness,omitempty"`
	// Records lists the record entry types this writer writes whenever
	// their event occurs, so a reader may take their absence on a path
	// as the event not having happened. Empty means no such promise,
	// which is what a converter over a native log without them sets.
	Records       []string `json:"records,omitempty"`
	CWD           string   `json:"cwd,omitempty"`
	ParentSession string   `json:"parent_session,omitempty"`
	// SpawnedBy is, for a subsession, the call_id of the parent's
	// function call that spawned it.
	SpawnedBy string `json:"spawned_by,omitempty"`
	// Base is the hash of the entry this session continues from, in
	// the session ParentSession names, or empty for a session that
	// starts fresh. A file with a base opens with the path to it, the
	// prefix, before any entry the session appended itself, and every
	// own entry hangs from the base. A base is never a leaf label.
	Base  string `json:"base,omitempty"`
	Media string `json:"media,omitempty"`
	// Redacted marks a redacted session: one that holds entries a
	// redactor made from entries of another session, its original, by
	// changing what was written after it was written. It is a session of
	// its own, with an ID of its own, whose hashes and references the
	// redactor computed over what it wrote, so the file walks and
	// verifies against itself and not against the original. It grows as
	// the redactor redacts what the original appends, and may be
	// resumed: each redacted entry carries its redacted member
	// ([RedactedOf]), and an entry appended natively carries none.
	Redacted bool `json:"redacted,omitempty"`
	// RedactedFrom, on a redacted session, names its original: see
	// [RedactedFrom]. It is defined from format 0.13 and is refused
	// without Redacted, with [ErrRedactedFrom]. A redacted_from member
	// in a file that declares an earlier minor, which was free to hold
	// one in any form, or one in a later file that does not decode as
	// the object, is kept in Extra as written and RedactedFrom is nil.
	// A header naming an earlier minor that holds one is never raised
	// to 0.13 or later, by Read in memory or by a writer before an
	// append, which is refused: see [Header.Raise]. Nor is a file one of
	// whose entries holds redacted under such a header: see
	// [ErrNoRaise].
	RedactedFrom *RedactedFrom `json:"-"`

	// Extra holds header fields this package does not define.
	Extra map[string]json.RawMessage `json:"-"`
}

// HasRecord reports whether the header promises that entries of type
// typ are written whenever their event occurs, so their absence means
// the event did not happen.
func (h Header) HasRecord(typ string) bool {
	for _, t := range h.Records {
		if t == typ {
			return true
		}
	}
	return false
}

// AllRecords are the three record entry types a harness that runs the
// loop itself can promise: run, dispatch and decision. A harness that
// also accepts inputs while a run is in flight adds [TypeQueued],
// which promises that every such input is recorded as a queued entry
// before it is acted on, so a reader may take the absence of one as
// nothing having been queued.
var AllRecords = []string{TypeRun, TypeDispatch, TypeDecision}

// Harness names the writer of a session.
type Harness struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// RedactedFrom is a redacted session's link to its original, the
// header's redacted_from member. Session is the original's ID. Profile
// names the redaction, its kind and its rules at a version, so two
// redactions of one original are told apart; a redaction that writes
// one derives the session's ID with [RedactedSessionID]. Which entries
// of the original each redacted entry was made from is the entry's own
// redacted member ([RedactedOf]), so the object pins no version: the
// session grows as the original does. Extra holds the members this
// package does not define, the namespaced ones a redaction records
// about itself among them, and a profile that is not a non-empty
// string, each kept as written. The entries and aligned members of an
// earlier draft of the format are members this package does not define,
// and are kept there too.
type RedactedFrom struct {
	Session string `json:"session"`
	Profile string `json:"profile,omitempty"`

	// Extra holds redacted_from members this package does not define.
	Extra map[string]json.RawMessage `json:"-"`
}

// ErrRedactedFrom is returned for a header whose redacted_from the
// format forbids: one on a session that is not redacted, one that names
// the session itself as its original, or, built in memory, one that
// names no original.
var ErrRedactedFrom = errors.New("agentsession: malformed redacted_from")

// redactedFromMinor is the first minor that defines redacted_from and
// an entry's redacted.
const redactedFromMinor = 13

// MarshalJSON emits the object with Extra flattened into it. A member
// of Extra that a typed field also writes is refused, since the object
// would hold it twice.
func (r RedactedFrom) MarshalJSON() ([]byte, error) {
	for k := range r.Extra {
		if k == "session" || k == "profile" && r.Profile != "" {
			return nil, fmt.Errorf("%w: %s both typed and in Extra", ErrRedactedFrom, k)
		}
	}
	type plain RedactedFrom
	return jsonx.MarshalWithUnknown(plain(r), r.Extra)
}

// UnmarshalJSON decodes the object, matching members by their exact
// names. It is refused unless session is a non-empty string; a profile
// that is not a non-empty string stays in Extra with the members this
// package does not define, so the object writes back as it was read.
func (r *RedactedFrom) UnmarshalJSON(data []byte) error {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	if all == nil {
		return fmt.Errorf("%w: not an object", ErrRedactedFrom)
	}
	var v RedactedFrom
	if json.Unmarshal(all["session"], &v.Session) != nil || v.Session == "" {
		return fmt.Errorf("%w: session is not a session id", ErrRedactedFrom)
	}
	delete(all, "session")
	if raw, ok := all["profile"]; ok && json.Unmarshal(raw, &v.Profile) == nil && v.Profile != "" {
		delete(all, "profile")
	} else {
		v.Profile = ""
	}
	if len(all) > 0 {
		v.Extra = all
	}
	*r = v
	return nil
}

// headerType is the "type" of the header line.
const headerType = "session"

var headerKeys = jsonx.Keys[Header]()

// MarshalJSON emits the header with its type discriminator first and
// Extra flattened into the object.
func (h Header) MarshalJSON() ([]byte, error) {
	type plain Header
	if h.RedactedFrom != nil {
		if _, dup := h.Extra["redacted_from"]; dup {
			return nil, fmt.Errorf("%w: both typed and in Extra", ErrRedactedFrom)
		}
	}
	body, err := jsonx.MarshalNoEscape(struct {
		plain
		RedactedFrom *RedactedFrom `json:"redacted_from,omitempty"`
	}{plain(h), h.RedactedFrom})
	if err != nil {
		return nil, err
	}
	head, err := jsonx.MarshalNoEscape(struct {
		Type string `json:"type"`
	}{headerType})
	if err != nil {
		return nil, err
	}
	return jsonx.JoinObjects(head, body, h.Extra), nil
}

// UnmarshalJSON decodes the header, keeping unknown fields in Extra.
func (h *Header) UnmarshalJSON(data []byte) error {
	type plain Header
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	if typ := jsonx.PeekString(all["type"]); typ != headerType {
		return fmt.Errorf("agentsession: header type %q, want %q", typ, headerType)
	}
	*h = Header(p)
	h.Extra = jsonx.ExtraKeys(all, headerKeys, "type")
	if raw, ok := h.Extra["redacted_from"]; ok && definesRedactedFrom(h.Format) {
		var r RedactedFrom
		if r.UnmarshalJSON(raw) == nil {
			h.RedactedFrom = &r
			delete(h.Extra, "redacted_from")
			if len(h.Extra) == 0 {
				h.Extra = nil
			}
		}
	}
	return nil
}

// definesRedactedFrom reports whether a header of format defines the
// redacted_from member: from 0.13 on. In an earlier file the name was
// free, so the member is one this package does not know.
func definesRedactedFrom(format string) bool {
	major, minor, err := ParseFormat(format)
	return err == nil && (major > 0 || minor >= redactedFromMinor)
}

// Validate checks the required header fields, that the format is one
// this package reads, and that a redacted_from names an original other
// than the session and is on a redacted session, as [ErrRedactedFrom]
// says.
func (h Header) Validate() error {
	major, _, err := ParseFormat(h.Format)
	if err != nil {
		return err
	}
	if major != FormatMajor {
		return fmt.Errorf("%w: %s", ErrUnsupportedFormat, h.Format)
	}
	if minor, _ := func() (int, error) { _, m, e := ParseFormat(h.Format); return m, e }(); major == 0 && minor > FormatMinor {
		// The 0.x series is exempt from the rule that a reader reads
		// every minor of its major: a later 0.x may have changed the
		// envelope, and a reader of 0.x supports the minors it names.
		return fmt.Errorf("%w: %s is later than this reader's %s", ErrUnsupportedFormat, h.Format, Format)
	}
	if h.ID == "" {
		return errors.New("agentsession: header id is required")
	}
	if h.CreatedAt.IsZero() {
		return errors.New("agentsession: header created_at is required")
	}
	if h.Payload == "" {
		return errors.New("agentsession: header payload is required")
	}
	if !strings.HasPrefix(h.Payload, "openresponses/") {
		return fmt.Errorf("agentsession: unsupported payload profile %q", h.Payload)
	}
	if r := h.RedactedFrom; r != nil {
		switch {
		case !h.Redacted:
			return fmt.Errorf("%w: on a session that is not redacted", ErrRedactedFrom)
		case r.Session == "":
			return fmt.Errorf("%w: names no session", ErrRedactedFrom)
		case r.Session == h.ID:
			return fmt.Errorf("%w: names the session itself, %s", ErrRedactedFrom, h.ID)
		}
	}
	return nil
}

// ParseFormat splits a format string such as "agentsession/0.1" into its
// major and minor versions.
func ParseFormat(format string) (major, minor int, err error) {
	name, version, ok := strings.Cut(format, "/")
	if !ok || name != "agentsession" {
		return 0, 0, fmt.Errorf("%w: %q", ErrUnsupportedFormat, format)
	}
	maj, min, ok := strings.Cut(version, ".")
	if !ok {
		return 0, 0, fmt.Errorf("%w: %q", ErrUnsupportedFormat, format)
	}
	if major, err = strconv.Atoi(maj); err != nil {
		return 0, 0, fmt.Errorf("%w: %q", ErrUnsupportedFormat, format)
	}
	if minor, err = strconv.Atoi(min); err != nil {
		return 0, 0, fmt.Errorf("%w: %q", ErrUnsupportedFormat, format)
	}
	return major, minor, nil
}

// fill sets the defaults a new session needs: a UUIDv7 ID, the current
// time, this package's format and payload profile.
func (h *Header) fill(now time.Time) {
	if h.Format == "" {
		h.Format = Format
	}
	if h.Payload == "" {
		h.Payload = Payload
	}
	if h.ID == "" {
		h.ID = NewSessionID()
	}
	if h.CreatedAt.IsZero() {
		h.CreatedAt = now.Round(0) // drop the monotonic reading; it never reaches disk
	}
}

// FormatMinor is the minor version this package writes. A file of an
// earlier minor is migrated in memory on read: from 0.5 an entry's id
// is its envelope hash, so every earlier entry is rehashed and keeps
// its old id in legacy_id. A 0.5 to 0.9 file reads as it stands, since
// 0.6 to 0.9 only add optional members and elements and 0.10 lets a
// dispatch elsewhere in the session stand for one on the path, for the
// answer rule and against the call having never started, which reads a
// 0.9 file's rebased call differently too; and for two rules 0.8 reads
// differently: instructions_omitted stays in force until a later config
// changes it, and a run whose pending call is held after its dispatch
// ends input_required, not aborted. 0.9 lets instructions_omitted name
// a run of the list in force by keep, which no 0.8 omitted part could
// be. 0.10 also marks a file written under 0.9's rules as they stood
// when they stopped changing. 0.11 accepts a run written resume over a
// segment that holds nothing, in a 0.9 or 0.10 file too, and adds the
// of member of an omitted keep, the omit setting, the judged_by link
// relation and the target member of a link; its writer names an
// instructions part out of force by its hash. 0.12 adds the peer link
// relation, the task, context and url members of a link that names a
// callee in another system, and its cancel member. 0.13 adds the
// redacted_from header member and the redacted entry member, and makes
// a redacted session one of its own; a 0.12 file is a 0.13 file without
// either, and one it holds there is kept as written, as a member this
// package does not know, and the file is not raised. 0.14 defines the
// universal root, which a leaf label may name, the host and instance
// members of an env entry's workspace, an output's failed member, an
// item's from_link, a reject's withdrawn member, which withdraws the
// dispatch it directly follows, and omit's outputs and images, which
// send placeholders; and it accepts a run written resume whose segment
// holds record entries alone. A 0.13 file is a 0.14 file that holds none of them, and each
// is read by its form in a file of any minor. 0.15 defines an item's
// copied_from, a queued steer's deliver, the result record entry and
// the trust member of an item, a result, a compaction and a branch
// summary. A 0.14 file is a 0.15 file that holds none of them, and each
// is read by its form in a file of any minor. 0.16 keeps a sidecar
// blob's media type in the file beside it in the session's directory
// ([SidecarTypeName]), and lets omit's outputs carry groups of their own
// placeholder texts ([OmitOutputs.Groups]); a 0.15 session is a 0.16
// session whose blobs have no type and whose omit holds no groups. 0.17
// defines an item's instructions_part and four instruction source
// values (product, agentsmd, agentskill, agentmemory); a 0.16 file is a
// 0.17 file that holds no instructions_part, which is read by its form
// in a file of any minor. 0.18 lets an instructions_part be a list of
// the layers a message was composed from; a 0.17 file is a 0.18 file whose instructions_part members are single
// objects, and the list too is read by its form in a file of any minor.
// 0.19 adds a subsession link's spawn_id, for a child the host started
// rather than a function call, and names a redacted session's original
// by a keyed pseudonym ([Pseudonym]); a 0.18 file is a 0.19 file whose
// subsession links all carry a call_id, and spawn_id is read by its form
// in a file of any minor. 0.20 adds a redaction rule alone: a
// redaction keeps a member whose value is drawn from a closed set as
// written; a 0.19 file is a 0.20 file. 0.21 adds record members and a
// trigger kind (Changes since 0.20 in RFC 0001); a 0.20 file is a 0.21
// file that holds none of them. 0.22 adds an env entry's checkouts
// ([Checkout]); a 0.21 file is a 0.22 file that holds none. 0.23
// defines the trigger kind callee ([TriggerCallee]) and its task member;
// a 0.22 file is a 0.23 file that holds none. 0.24 changes a rule for
// readers alone, the cost of delegated work, each entry once across
// the sessions counted ([DelegatedWork]); a 0.23 file is a 0.24 file.
// 0.25 adds an env entry's place member, the place statement beside its
// workspace ([EnvEntry.SetPlace]); a 0.24 file is a 0.25 file that holds
// none. 0.26 adds the record entry type presentation
// ([PresentationEntry]) and a meaning on a path for two members of a
// function call output item, interim and late ([MemberInterim],
// [MemberLate]); a 0.25 file is a 0.26 file that holds neither. 0.27
// adds a third member of that kind, is_error ([MemberIsError]); a 0.26
// file is a 0.27 file that holds none. 0.28 adds the request member of a
// compaction, the request that wrote its summary ([SummaryRequest]), and
// lets an item's from_link name a subsession link; a 0.27 file is a 0.28 file that holds none, and it
// is read by its form in a file of any minor.
const FormatMinor = 28

// hashedMinor is the first minor whose entry ids are envelope hashes.
// A file below it is rehashed on read.
const hashedMinor = 5

// migrate brings a header of an earlier minor version up to the current
// one in memory. The 0.x series is exempt from the rule that a minor
// version changes nothing a reader depends on, so a reader reads a
// file before 0.5 by rewriting it; the entries are rewritten by Read,
// and the header takes the current format, as a 0.5 header does with
// nothing rewritten, unless [Header.Raise] refuses it.
func migrate(h *Header) error {
	major, _, err := ParseFormat(h.Format)
	if err != nil {
		return err
	}
	if major != FormatMajor {
		return fmt.Errorf("%w: %s", ErrUnsupportedFormat, h.Format)
	}
	_, minor, _ := ParseFormat(h.Format)
	if minor >= FormatMinor {
		return nil
	}
	if h.Raise(Format) == nil {
		return nil
	}
	h.Format = heldFormat(h.Format)
	return nil
}

// heldFormat is the format a session read from a file that declared
// format holds in memory when the file may not be raised past 0.12: a
// header holding redacted_from from before 0.13, or an entry holding
// redacted under one. It writes back under its own format, and an
// append to it is refused. A file before 0.5 still takes the last minor
// that does not define either member, since its entries are rehashed as
// 0.5's.
func heldFormat(format string) string {
	if _, minor, _ := ParseFormat(format); minor < hashedMinor {
		return lastBeforeRedactedFrom
	}
	return format
}

// lastBeforeRedactedFrom is the last format that does not define
// redacted_from or an entry's redacted.
var lastBeforeRedactedFrom = fmt.Sprintf("agentsession/%d.%d", FormatMajor, redactedFromMinor-1)

// ErrNoRaise is returned for a file a writer may not raise to the
// format it writes, and so for an append to its session: one whose
// header names a minor before 0.13 and holds a redacted_from member, or
// one an entry of which holds a redacted member under such a header, in
// any form, which the raise would give a meaning it was not written
// with. It is an [ErrUnsupportedFormat], since this writer cannot append
// under the header's own format either.
var ErrNoRaise = fmt.Errorf("%w: the file holds redacted_from or redacted from before 0.13 and is not raised", ErrUnsupportedFormat)

// Raise sets the header's format to format, as a writer does to the
// header of a session whose header names an earlier minor before it
// appends to it, so a reader of that minor refuses the session rather
// than misread what was appended. It refuses with [ErrNoRaise], and
// leaves the header as it was, to raise to 0.13 or later a header that
// names an earlier minor and holds redacted_from, typed or in Extra.
// Raise does not compare the two formats: the caller raises only to a
// later one.
//
// Raise sees the header alone, and so not an entry holding redacted
// under it, which also forbids the raise. [Session.RaiseRefused] is the
// whole rule, header and entries. [Session.Append] and
// [Session.Prepare] apply it, and a store prepares every entry on its
// session before it raises the stored header on an append; a store that
// raises one outside an append, as an exchange or a fork's create does,
// calls RaiseRefused first.
func (h *Header) Raise(format string) error {
	if err := h.raiseRefused(format); err != nil {
		return err
	}
	h.Format = format
	return nil
}

// raiseRefused is [ErrNoRaise], wrapped with the formats, when the
// header may not be raised to format, and nil when it may.
func (h *Header) raiseRefused(format string) error {
	if definesRedactedFrom(h.Format) || !definesRedactedFrom(format) {
		return nil
	}
	if _, held := h.Extra["redacted_from"]; !held && h.RedactedFrom == nil {
		return nil
	}
	return fmt.Errorf("%w: %s to %s", ErrNoRaise, h.Format, format)
}
