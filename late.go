package agentsession

import (
	"errors"
	"fmt"

	"github.com/ChristopherDavenport/openresponses"
)

// ErrBadLate is returned for an interim or late member the format does
// not define where it is written: on an item that is no function call
// output (RFC 0001, item, since 0.26), or a late member whose status is
// not one of [LateCompleted], [LateFailed] and [LateCancelled].
var ErrBadLate = errors.New("agentsession: interim or late member is not defined here")

// ErrBadLateCall is returned by [Session.VerifyRecords] for a late
// output whose call_id names no function call before it on its path.
var ErrBadLateCall = errors.New("agentsession: late output names no function call before it")

// verifyLateCalls checks every late output on a path against the
// function calls before it.
func verifyLateCalls(path []Entry) error {
	calls := map[string]bool{} // call_id -> a function call before
	for _, e := range path {
		it, ok := e.(*ItemEntry)
		if !ok {
			continue
		}
		switch v := it.Item.(type) {
		case *openresponses.FunctionCall:
			calls[v.CallID] = true
		case *openresponses.FunctionCallOutput:
			if it.Late != nil && !calls[v.CallID] {
				return fmt.Errorf("%w: %s names %q", ErrBadLateCall, it.ID, v.CallID)
			}
		}
	}
	return nil
}
