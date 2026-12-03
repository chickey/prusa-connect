package connectorapitest

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
)

// The rule a driver that reports a print is held to: every print has an id.
//
// A host names the row it keeps for a print, and the two events it publishes
// about it, by the value at /job/id. A driver that reports a file, a progress
// or an outcome and no id therefore reports a print no host can record.

// jobWatchWindow is how long the case reads the state channel for. It is short
// because it is watching a machine that is doing whatever it was doing: a
// driver whose machine is idle reports no print at all, and the case says so
// rather than waiting for one.
const jobWatchWindow = 2 * time.Second

// stateGrace is how long the case reads on past the window when the last patch
// was a new id beside a free bed, for the state a driver may send after it.
const stateGrace = 500 * time.Millisecond

// jobPathPrefix is the part of the tree a print is addressed under.
const jobPathPrefix = "/job/"

// machineStatePath is the machine's own state, and freeBed the states that say
// no print is on the bed. A host opens no print from a new id read beside one
// of them: see connectorapi.JobIDPath.
const machineStatePath = "/state"

//nolint:gochecknoglobals // a fixed set, read-only after init.
var freeBed = []string{"IDLE", "READY"}

// checkJobsCarryAnID reads the state channel and holds every print path the
// driver reported to connectorapi.JobIDRule.
//
// What it does not demonstrate: a machine that printed nothing during the
// window reports nothing, and the case passes with the log saying so. The rule
// is still the driver's to keep, and its own tests are where a print is staged.
func checkJobsCarryAnID(t *testing.T, session connectorapi.Session) {
	t.Helper()

	patches := session.State()
	if patches == nil {
		t.Fatal("State returned a nil channel, which a subscriber ranges over forever")
	}

	reported, held, idleOnly := watchJobPaths(patches)

	for _, id := range idleOnly {
		t.Errorf("this driver reported the new id %s at %s only while %s said %s. A host opens no "+
			"print from it: report a new id with a state that says the print is on the bed or has ended",
			id, connectorapi.JobIDPath, machineStatePath, strings.Join(freeBed, " or "))
	}

	if len(reported) == 0 {
		t.Log("this machine reported no print during the case, so nothing here was exercised. " +
			"The rule stands: " + connectorapi.JobIDRule)

		return
	}

	if held {
		return
	}

	t.Errorf("this driver reported a print at %s and never at %s. %s",
		strings.Join(reported, ", "), connectorapi.JobIDPath, connectorapi.JobIDRule)
}

// watchJobPaths reads the channel for one window and returns the print paths
// the driver wrote, whether the id was among them, and the new ids that only
// ever stood beside a state that says the bed is free.
func watchJobPaths(patches <-chan connectorapi.StatePatch) (reported []string, held bool, idleOnly []string) {
	seen := map[string]bool{}
	ids := newIDWatch()

	window := time.NewTimer(jobWatchWindow)
	defer window.Stop()

	var grace <-chan time.Time

	for {
		select {
		case patch, open := <-patches:
			if !open {
				return reported, held, ids.idleOnly()
			}

			ids.see(patch)

			if !strings.HasPrefix(patch.Path, jobPathPrefix) || seen[patch.Path] {
				continue
			}

			seen[patch.Path] = true

			if patch.Path == connectorapi.JobIDPath {
				held = true

				continue
			}

			reported = append(reported, patch.Path)
		case <-window.C:
			if ids.last == "" {
				return reported, held, ids.idleOnly()
			}

			grace = time.After(stateGrace)
		case <-grace:
			return reported, held, ids.idleOnly()
		}
	}
}

// idWatch follows the machine's state and its job id, and keeps the new ids
// no state but a free bed has stood beside yet.
//
// 0 is not held against a driver: it names no print, a machine may report it
// between prints, and a host skips it.
type idWatch struct {
	// state is the machine's last state, empty until the driver reports one,
	// and id the last id. last is the id the latest patch added to waiting,
	// and empty once another patch followed it: its state may still be on the
	// way when the window ends, and the case reads on for stateGrace.
	state, id, last string
	waiting         map[string]bool
}

// noPrint is the id a machine may report while it holds no print.
const noPrint = "0"

func newIDWatch() *idWatch { return &idWatch{waiting: map[string]bool{}} }

// see takes one patch.
func (w *idWatch) see(patch connectorapi.StatePatch) {
	w.last = ""

	switch patch.Path {
	case machineStatePath:
		w.state = textOf(patch.Value)
		if !slices.Contains(freeBed, w.state) {
			delete(w.waiting, w.id)
		}
	case connectorapi.JobIDPath:
		if next := textOf(patch.Value); next != w.id {
			w.id = next
			if next != noPrint && slices.Contains(freeBed, w.state) {
				w.waiting[next] = true
				w.last = next
			}
		}
	}
}

// idleOnly is the waiting ids in a stable order.
func (w *idWatch) idleOnly() []string {
	out := make([]string, 0, len(w.waiting))
	for id := range w.waiting {
		out = append(out, id)
	}

	slices.Sort(out)

	return out
}

// textOf reads a node as text: a JSON string as its content, anything else as
// the driver encoded it.
func textOf(value []byte) string {
	var text string
	if json.Unmarshal(value, &text) == nil {
		return text
	}

	return strings.TrimSpace(string(value))
}
