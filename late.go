package agentsession

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ChristopherDavenport/openresponses"
)

// The members of a function call output item that RFC 0001 (item,
// since 0.26) gives a meaning on a path. They are the payload
// profile's shared extension members, named by the extension slug, and
// members of the item: they are in the request the path builds and
// under every hash the item is, and an entry carries them as it
// carries the rest of the item.
const (
	// MemberInterim names the interim member: the output was written in
	// its call's turn and the call's work goes on after it.
	MemberInterim = "openresponses-experimental.interim"
	// MemberLate names the late member: the item is the call's late
	// output, what the callee handed back after the call's turn.
	MemberLate = "openresponses-experimental.late"
	// MemberIsError names the is_error member, since 0.27: the output is
	// an error result, the tool ran and its answer says it failed. Its
	// value is the boolean true. It is not a status: a late output of
	// status completed may be an error result.
	MemberIsError = "openresponses-experimental.is_error"
)

// Interim is the interim member of a function call output item (RFC
// 0001, item, since 0.26).
type Interim struct {
	// Task is the callee's ID for the work, as a callee trigger's task
	// is. It is empty when the member names none.
	Task string `json:"task,omitempty"`
}

// Statuses a [Late] output may carry.
const (
	// LateCompleted: the callee finished the work.
	LateCompleted = "completed"
	// LateFailed: the callee's work failed.
	LateFailed = "failed"
	// LateCancelled: the work was cancelled.
	LateCancelled = "cancelled"
)

// Late is the late member of a function call output item (RFC 0001,
// item, since 0.26).
type Late struct {
	// Status is how the work ended: [LateCompleted], [LateFailed] or
	// [LateCancelled].
	Status string `json:"status"`
	// Task is the callee's ID for the work, as [Interim]'s is. It is
	// empty when the member names none.
	Task string `json:"task,omitempty"`
}

// lateStatus reports whether s is one of the three statuses.
func lateStatus(s string) bool {
	return s == LateCompleted || s == LateFailed || s == LateCancelled
}

// ErrBadLate is returned by an append of an item that carries an interim
// or late member where the format does not define it: on an item that is
// no function call output, or in a form it does not define (an object
// whose task, when present, is a string, and for late a status of the
// three); and by [Session.VerifyRecords] for a path that holds one (RFC
// 0001, item, since 0.26).
var ErrBadLate = errors.New("agentsession: interim or late member is not defined here")

// ErrBadLateCall is returned by [Session.VerifyRecords] for a late
// output whose call_id names no function call before it on its path.
var ErrBadLateCall = errors.New("agentsession: late output names no function call before it")

// ErrLateRepeated is returned by an append of a late output for a call
// that already has one on its path, and by [Session.VerifyRecords] for a
// path that holds two: a path holds at most one late output for a call.
var ErrLateRepeated = errors.New("agentsession: a second late output for one call on a path")

// ErrBadIsError is returned by an append of an item that carries an
// is_error member where the format does not define it: on an item that
// is no function call output, or whose value is no boolean; and by
// [Session.VerifyRecords] for a path that holds one (RFC 0001, item,
// since 0.27).
var ErrBadIsError = errors.New("agentsession: is_error member is not defined here")

// extraOf returns the members of the item the payload profile does not
// define, as they decode: a map, nil when there are none or the item is
// of a type that holds none.
func extraOf(item openresponses.Item) map[string]any {
	switch v := item.(type) {
	case *openresponses.FunctionCallOutput:
		return v.Extra
	case *openresponses.FunctionCall:
		return v.Extra
	case *openresponses.Message:
		return v.Extra
	case *openresponses.ReasoningItem:
		return v.Extra
	case *openresponses.UnknownItem:
		var m map[string]any
		if json.Unmarshal(v.Raw, &m) != nil {
			return nil
		}
		return m
	}
	return nil
}

// memberForm decodes the member name of the item into v, reporting
// whether the item holds it (present) and whether it decodes into v
// (ok), a value of another shape being present and not ok.
func memberForm(item openresponses.Item, name string, v any) (present, ok bool) {
	raw, held := extraOf(item)[name]
	if !held {
		return false, false
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return true, false
	}
	if json.Unmarshal(data, &map[string]json.RawMessage{}) != nil {
		return true, false // not an object
	}
	return true, json.Unmarshal(data, v) == nil
}

// InterimOf returns the interim member of a function call output item
// (RFC 0001, item, since 0.26), and whether the item carries one in the
// form the format defines: an object whose task, when present, is a
// string. An item with the member in another form has none here, and
// [Session.VerifyRecords] reports it.
func InterimOf(item openresponses.Item) (*Interim, bool) {
	if _, ok := item.(*openresponses.FunctionCallOutput); !ok {
		return nil, false
	}
	var v Interim
	if _, ok := memberForm(item, MemberInterim, &v); !ok {
		return nil, false
	}
	return &v, true
}

// LateOf returns the late member of a function call output item (RFC
// 0001, item, since 0.26), and whether the item carries one in the form
// the format defines: an object with a status of the three and a task,
// when present, that is a string. An item with the member in another
// form has none here, and [Session.VerifyRecords] reports it.
func LateOf(item openresponses.Item) (*Late, bool) {
	if _, ok := item.(*openresponses.FunctionCallOutput); !ok {
		return nil, false
	}
	var v Late
	if _, ok := memberForm(item, MemberLate, &v); !ok || !lateStatus(v.Status) {
		return nil, false
	}
	return &v, true
}

// MarkInterim writes the interim member into out: the output was
// written in its call's turn and the work goes on, task naming it in
// the callee's terms when it is not empty. It changes out, so it is for
// an item not yet appended.
func MarkInterim(out *openresponses.FunctionCallOutput, task string) {
	m := map[string]any{}
	if task != "" {
		m["task"] = task
	}
	setExtra(out, MemberInterim, m)
}

// MarkLate writes the late member into out: the item is the call's late
// output, the work ended as status says, one of [LateCompleted],
// [LateFailed] and [LateCancelled], task naming it in the callee's terms
// when it is not empty. It changes out, so it is for an item not yet
// appended; an append refuses a status that is none of the three.
func MarkLate(out *openresponses.FunctionCallOutput, status, task string) {
	m := map[string]any{"status": status}
	if task != "" {
		m["task"] = task
	}
	setExtra(out, MemberLate, m)
}

// IsErrorOf reports whether a function call output item carries the
// is_error member true (RFC 0001, item, since 0.27): the output is an
// error result, as MCP's isError says of a tool result. It is false for
// an item without the member, with it false, with it in another form
// ([Session.VerifyRecords] reports that), and for an item that is no
// function call output.
func IsErrorOf(item openresponses.Item) bool {
	if _, ok := item.(*openresponses.FunctionCallOutput); !ok {
		return false
	}
	v, _ := extraOf(item)[MemberIsError].(bool)
	return v
}

// MarkError writes the is_error member, true, into out: the output is
// an error result. It is independent of [MarkInterim] and [MarkLate]
// and composes with them in either order. It changes out, so it is for
// an item not yet appended.
func MarkError(out *openresponses.FunctionCallOutput) {
	if out.Extra == nil {
		out.Extra = map[string]any{}
	}
	out.Extra[MemberIsError] = true
}

func setExtra(out *openresponses.FunctionCallOutput, name string, v map[string]any) {
	if out.Extra == nil {
		out.Extra = map[string]any{}
	}
	out.Extra[name] = v
}

// checkLateForm reports an item that carries interim or late where the
// format does not define it, as [ErrBadLate], and one that carries
// is_error where the format does not define it, as [ErrBadIsError].
func checkLateForm(item openresponses.Item) error {
	if raw, held := extraOf(item)[MemberIsError]; held {
		if _, ok := item.(*openresponses.FunctionCallOutput); !ok {
			return fmt.Errorf("%w: %s", ErrBadIsError, MemberIsError)
		}
		if _, isBool := raw.(bool); !isBool {
			return fmt.Errorf("%w: %s", ErrBadIsError, MemberIsError)
		}
	}
	for _, name := range []string{MemberInterim, MemberLate} {
		if _, held := extraOf(item)[name]; !held {
			continue
		}
		var ok bool
		if name == MemberInterim {
			_, ok = InterimOf(item)
		} else {
			_, ok = LateOf(item)
		}
		if !ok {
			return fmt.Errorf("%w: %s", ErrBadLate, name)
		}
	}
	return nil
}

// verifyLate checks the interim and late members on a path: each in the
// form the format defines on a function call output, each late output
// for a call a function call before it names, and one late output at
// most for a call.
func verifyLate(path []Entry) error {
	calls := map[string]bool{} // call_id -> a function call before
	late := map[string]bool{}  // call_id -> a late output before
	for _, e := range path {
		it, ok := e.(*ItemEntry)
		if !ok {
			continue
		}
		if err := checkLateForm(it.Item); err != nil {
			return fmt.Errorf("%w (entry %s)", err, it.ID)
		}
		switch v := it.Item.(type) {
		case *openresponses.FunctionCall:
			calls[v.CallID] = true
		case *openresponses.FunctionCallOutput:
			if _, isLate := LateOf(v); !isLate {
				continue
			}
			if !calls[v.CallID] {
				return fmt.Errorf("%w: %s names %q", ErrBadLateCall, it.ID, v.CallID)
			}
			if late[v.CallID] {
				return fmt.Errorf("%w: %s for %q", ErrLateRepeated, it.ID, v.CallID)
			}
			late[v.CallID] = true
		}
	}
	return nil
}
