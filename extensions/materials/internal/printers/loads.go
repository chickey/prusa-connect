package printers

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/event"

	"github.com/prusa3d/materials/internal/assign"
	"github.com/prusa3d/materials/internal/stock"
)

// Load identifies one busy period. Finished means the printer returned to standby.
type Load struct {
	ID       string
	Finished bool
	// Published snapshots share these slices. Each change creates a new slice.
	lost []connectorapi.ToolID
	// emptied are the tools seen with no material while the load ran.
	emptied []connectorapi.ToolID
	// pending stays after its load ends, so a page can show why a choice was
	// discarded. Published snapshots share the map. Each change creates a new map.
	pending map[connectorapi.ToolID]Pending
}

// The states of a pending choice.
const (
	Waiting   = "waiting"
	Assigned  = "assigned"
	Discarded = "discarded"
)

// Pending is a material or a spool a person picked for a tool while the
// printer loaded filament. The follower puts it on the tool when the load
// finishes.
type Pending struct {
	// MaterialUUID or SpoolID, one of the two, as the person sent it.
	MaterialUUID string
	SpoolID      *int64
	// Name is the material's name, for a page to show.
	Name string
	// By is the person who picked it. The assignment is written as theirs.
	By     string
	LoadID string
	State  string
	// Reason says why the choice was discarded. It is empty for a choice the
	// store kept failing to write.
	Reason assign.Reason
	// tries counts the writes that failed for no reason the rules or the
	// stock give.
	tries int
}

// writeTries bounds the windows that retry a choice the store failed to write.
const writeTries = 3

// ForTool returns the load id while the same tool can still confirm it.
func (load Load) ForTool(tool connectorapi.ToolID) string {
	if slices.Contains(load.lost, tool) {
		return ""
	}
	return load.ID
}

// Emptied says whether the tool was seen with no material during the load.
func (load Load) Emptied(tool connectorapi.ToolID) bool {
	return slices.Contains(load.emptied, tool)
}

// WithEmptied answers the load with the tool seen with no material.
func (load Load) WithEmptied(tool connectorapi.ToolID) Load {
	if !load.Emptied(tool) {
		load.emptied = append(slices.Clip(load.emptied), tool)
	}
	return load
}

// sawEmpty notes each tool of the tree that reports no material.
func (load Load) sawEmpty(tree connectorapi.ToolTree) Load {
	for id, t := range tree.Tools {
		if t != nil && t.Material != nil && *t.Material == connectorapi.NoMaterial {
			load = load.WithEmptied(id)
		}
	}
	return load
}

// Pending answers the choice kept for the tool.
func (load Load) Pending(tool connectorapi.ToolID) (Pending, bool) {
	p, ok := load.pending[tool]
	return p, ok
}

// With answers the load with p kept for the tool.
func (load Load) With(tool connectorapi.ToolID, p Pending) Load {
	load.pending = maps.Clone(load.pending)
	if load.pending == nil {
		load.pending = map[connectorapi.ToolID]Pending{}
	}
	load.pending[tool] = p
	return load
}

// Without answers the load with no choice kept for the tool.
func (load Load) Without(tool connectorapi.ToolID) Load {
	if _, ok := load.pending[tool]; ok {
		load.pending = maps.Clone(load.pending)
		delete(load.pending, tool)
	}
	return load
}

// discard marks a choice still waiting on the tool discarded with reason.
func (load Load) discard(tool connectorapi.ToolID, reason assign.Reason) Load {
	if p, ok := load.pending[tool]; ok && p.State == Waiting {
		p.State, p.Reason = Discarded, reason
		return load.With(tool, p)
	}
	return load
}

// ended answers what stays of a load that ended: no id, and its choices,
// each one still waiting discarded. An assigned one stays assigned until
// the next load, so a page still open on it does not see it vanish.
func (load Load) ended() Load {
	out := Load{}
	for tool, p := range load.pending {
		if p.State == Waiting {
			p.State, p.Reason = Discarded, assign.LoadInterrupted
		}
		out = out.With(tool, p)
	}
	return out
}

// AfterLoad says whether a choice made during the load loadID may go on the
// tool now. A load that ended, or a tool that left it or reports no
// material, answers LoadInterrupted. A load still running answers WhileBusy.
// A finished one answers what the rules say of the candidate, and NotLoaded
// when they allow it but the tool was never seen empty during the load: a
// filament change cancelled before the unload ends with the old filament in.
// An MMU slot is exempt, since a load to the nozzle does not change the
// slot's filament.
func (p Printer) AfterLoad(id connectorapi.ToolID, loadID string, c assign.Candidate) assign.Reason {
	t := p.Tools.Tools[id]
	switch {
	case loadID == "" || p.Load.ForTool(id) != loadID || !p.Connected || !assign.HoldsMaterial(t) ||
		t.Material == nil:
		return assign.LoadInterrupted
	case !p.Load.Finished:
		return assign.WhileBusy
	}
	reason := assign.MayAssign(assign.StateOf(p.Connected, p.State), assign.ToolOf(*t), c)
	if reason == assign.Allowed && !p.Load.Emptied(id) && t.Type != connectorapi.ToolTypeFeederSlot {
		return assign.NotLoaded
	}
	return reason
}

// Choose answers the load with c waiting on the tool. It answers false while
// the load c names is not running on the tool, such as one that finished.
func (p Printer) Choose(id connectorapi.ToolID, c Pending) (Load, bool) {
	if p.Load.Finished || p.AfterLoad(id, c.LoadID, assign.Candidate{}) != assign.WhileBusy {
		return p.Load, false
	}
	c.State, c.Reason = Waiting, ""
	return p.Load.With(id, c), true
}

// Choose keeps c for the tool until the printer's load finishes. It answers
// false when that load is not running, and keeps nothing.
func (f *Follower) Choose(deviceID string, tool connectorapi.ToolID, c Pending) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	d, ok := f.printers[deviceID]
	if !ok {
		return false
	}
	p := printerOf(d)
	p.Load = f.loads[deviceID]
	load, kept := p.Choose(tool, c)
	if kept {
		f.loads[deviceID] = load
	}
	return kept
}

// Dismiss forgets the choice kept for the tool, whatever its state. It does
// not wait for the store: a dismiss that lands after mayWrite let a write
// through, and before that write commits, leaves the choice assigned.
func (f *Follower) Dismiss(deviceID string, tool connectorapi.ToolID) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if load, ok := f.loads[deviceID]; ok {
		f.loads[deviceID] = load.Without(tool)
	}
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
			f.endLoad(id)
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
		// A new load drops what became of the last one. A choice still
		// waiting for the last one is discarded. A tool empty already, such
		// as one unloaded before, counts as seen empty.
		if before != assign.Busy {
			next := Load{ID: rand.Text()}.sawEmpty(connectorapi.ReadTools(f.printers[id].State))
			for tool, c := range f.loads[id].pending {
				if c.State == Waiting {
					c.State, c.Reason = Discarded, assign.LoadInterrupted
					next = next.With(tool, c)
				}
			}
			f.loads[id] = next
		}
	case assign.Standby:
		if load, ok := f.loads[id]; ok && load.ID != "" {
			load.Finished = true
			f.loads[id] = load
		}
	case assign.Offline, assign.Printing, assign.Other:
		f.endLoad(id)
	}
}

// endLoad ends the printer's load, and keeps what is left to show.
func (f *Follower) endLoad(id string) {
	if load := f.loads[id].ended(); len(load.pending) > 0 {
		f.loads[id] = load
	} else {
		delete(f.loads, id)
	}
}

// A tool can stop reporting or become disabled while its paths remain in the
// tree. A tool that reports no material while the load runs was unloaded.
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
			load = load.discard(tool, assign.LoadInterrupted)
		}
	}
	if load.ID != "" && !load.Finished {
		load = load.sawEmpty(after)
	}
	f.loads[id] = load
}

// refusal is a choice the rules refuse, with their reason.
type refusal assign.Reason

func (r refusal) Error() string { return "the rules refuse the choice: " + string(r) }

// errSuperseded stops the write of a choice that is no longer the one
// waiting on the tool: a person cancelled it or assigned the tool since.
var errSuperseded = errors.New("the choice was cancelled or replaced")

// stockReasons are the stock refusals a choice can meet at the end of its
// load, as the reason it is discarded with.
var stockReasons = []struct {
	err    error
	reason assign.Reason
}{
	{stock.ErrSpoolOnAnotherTool, assign.SpoolOnAnotherTool},
	{stock.ErrSpoolArchived, assign.SpoolArchived},
	{stock.ErrNotFound, assign.ChoiceGone},
}

// due is a choice that waits on a finished load.
type due struct {
	device string
	tool   connectorapi.ToolID
	choice Pending
}

// settle puts each choice that waits on a finished load on its tool, through
// the rules a person's assign goes through, and marks it assigned or
// discarded. A write that fails for no reason the rules or the stock give is
// logged, and the choice waits for the next window, a few times at most, so
// one bad choice does not stop the follower.
func (f *Follower) settle(ctx context.Context) error {
	for _, d := range f.due() {
		state, reason, err := f.assignChoice(ctx, d.device, d.tool, d.choice)
		if errors.Is(err, errSuperseded) {
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			f.log.WarnContext(ctx, "a choice made during a load could not be assigned",
				"printer", d.device, "tool", d.tool, "error", err)
		}
		f.settled(d, state, reason, err)
	}

	return nil
}

// due answers the choices that wait on a finished load.
func (f *Follower) due() []due {
	f.mu.Lock()
	defer f.mu.Unlock()

	var todo []due
	for _, device := range slices.Sorted(maps.Keys(f.loads)) {
		load := f.loads[device]
		if !load.Finished {
			continue
		}
		for _, tool := range slices.Sorted(maps.Keys(load.pending)) {
			if c := load.pending[tool]; c.State == Waiting {
				todo = append(todo, due{device, tool, c})
			}
		}
	}
	return todo
}

// settled records what became of a choice that still waits: its state and
// reason, or one more failed write.
func (f *Follower) settled(d due, state string, reason assign.Reason, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	load := f.loads[d.device]
	current, ok := load.pending[d.tool]
	if !ok || !current.waits(d.choice) {
		return
	}
	switch {
	case err == nil:
		current.State, current.Reason = state, reason
	case current.tries+1 < writeTries:
		current.tries++
	default:
		current.State, current.Reason = Discarded, ""
	}
	f.loads[d.device] = load.With(d.tool, current)
}

// waits says whether p is still c waiting: the same load and the same pick.
func (p Pending) waits(c Pending) bool {
	return p.State == Waiting && p.LoadID == c.LoadID && p.MaterialUUID == c.MaterialUUID &&
		(p.SpoolID == nil) == (c.SpoolID == nil) && (p.SpoolID == nil || *p.SpoolID == *c.SpoolID)
}

// assignChoice writes one choice as its person's assignment, when mayWrite
// lets it. A tool whose spool the printer read off an NFC tag keeps it, and
// the choice counts as assigned when that is the spool, or the material, the
// person picked. A stock refusal discards the choice with its reason. Any
// other error is answered as it is.
func (f *Follower) assignChoice(ctx context.Context, device string, tool connectorapi.ToolID, c Pending,
) (string, assign.Reason, error) {
	_, err := f.store.AssignIf(ctx, c.By, stock.Assignment{
		DeviceID: device, ToolID: string(tool), MaterialUUID: c.MaterialUUID, SpoolID: c.SpoolID,
		By: stock.ByPerson,
	}, f.mayWrite(device, tool, c))

	for _, s := range stockReasons {
		if errors.Is(err, s.err) {
			return Discarded, s.reason, nil
		}
	}

	reason, refused := errors.AsType[refusal](err)
	switch {
	case !refused:
		return Assigned, "", err
	case assign.Reason(reason) == assign.ReadOffTag:
		read, readErr := f.readPick(ctx, device, tool, c)
		if readErr != nil || read {
			return Assigned, "", readErr
		}
	}

	return Discarded, assign.Reason(reason), nil
}

// mayWrite lets a choice go on the tool only while it still waits there.
// Then AfterLoad decides, on the printer as it is at the write.
func (f *Follower) mayWrite(device string, tool connectorapi.ToolID, c Pending) func(stock.Assignment) error {
	return func(a stock.Assignment) error {
		p, ok := f.Printer(device)
		if !ok {
			return refusal(assign.LoadInterrupted)
		}
		if current, kept := p.Load.Pending(tool); !kept || !current.waits(c) {
			return errSuperseded
		}
		reason := p.AfterLoad(tool, c.LoadID, assign.Candidate{Abbreviation: a.Abbreviation, Type: a.Type})
		if reason != assign.Allowed {
			return refusal(reason)
		}
		return nil
	}
}

// readPick says whether the tool holds the spool, or the material, c picked.
func (f *Follower) readPick(ctx context.Context, device string, tool connectorapi.ToolID, c Pending) (bool, error) {
	on, err := f.store.Assignments(ctx, device)
	if err != nil {
		return false, err
	}
	for _, a := range on {
		picked := (c.SpoolID != nil && a.SpoolID != nil && *a.SpoolID == *c.SpoolID) ||
			(c.SpoolID == nil && a.MaterialUUID == c.MaterialUUID)
		if a.ToolID == string(tool) && picked {
			return true, nil
		}
	}
	return false, nil
}
