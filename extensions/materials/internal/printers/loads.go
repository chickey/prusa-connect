package printers

import (
	"crypto/rand"
	"encoding/json"
	"slices"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/event"

	"github.com/prusa3d/materials/internal/assign"
)

// Load identifies one busy period. Finished means the printer returned to standby.
// The operator still confirms that an untagged spool loaded successfully.
type Load struct {
	ID       string
	Finished bool
	// Published snapshots share this slice. Each change creates a new slice.
	lost []connectorapi.ToolID
}

// ForTool returns the load id while the same tool can still confirm it.
func (load Load) ForTool(tool connectorapi.ToolID) string {
	if slices.Contains(load.lost, tool) {
		return ""
	}
	return load.ID
}

// State events arrive in order. Telemetry can skip a short stop between samples.
func (f *Follower) loadEvents(facts []json.RawMessage) {
	for _, raw := range facts {
		var e event.Envelope
		if json.Unmarshal(raw, &e) != nil {
			continue
		}
		id, ok := deviceOf(e.Subject)
		if !ok {
			continue
		}
		switch e.Type {
		case event.TypeDevicePresenceChanged:
			delete(f.loads, id)
		case event.TypeDeviceStateChanged:
			var change event.StateChanged
			if json.Unmarshal(e.Data, &change) == nil && f.printers[id].Connected {
				f.observeLoad(id, change)
			}
		}
	}
}

// A load ends in any standby state. After a stopped print the firmware
// answers STOPPED again once a load is done, so STOPPED finishes one too.
func (f *Follower) observeLoad(id string, change event.StateChanged) {
	before, after := assign.StateOf(true, change.From), assign.StateOf(true, change.To)
	switch after {
	case assign.Busy:
		if before != assign.Busy {
			f.loads[id] = Load{ID: rand.Text()}
		}
	case assign.Standby:
		if load, ok := f.loads[id]; ok {
			load.Finished = true
			f.loads[id] = load
		}
	case assign.Offline, assign.Printing, assign.Other:
		delete(f.loads, id)
	}
}

// A tool can stop reporting or become disabled while its paths remain in the tree.
func (f *Follower) checkLoadTools(id string, before, after connectorapi.ToolTree) {
	load, ok := f.loads[id]
	if !ok {
		return
	}
	for tool, old := range before.Tools {
		current := after.Tools[tool]
		if load.ForTool(tool) != "" && assign.HoldsMaterial(old) && old.Material != nil &&
			(!assign.HoldsMaterial(current) || current.Material == nil) {
			load.lost = append(slices.Clip(load.lost), tool)
			f.loads[id] = load
		}
	}
}
