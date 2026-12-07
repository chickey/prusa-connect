package printers

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/prusa3d/prusa-connect/sdk/busapi"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/event"

	"github.com/prusa3d/materials/internal/assign"
	"github.com/prusa3d/materials/internal/stock"
)

// loading is a follower over p1, whose tool 0 reports itself empty, and a
// custom PLA of alice's to pick.
type loading struct {
	*world

	material stock.Custom
}

func startLoading(t *testing.T, state string) *loading {
	t.Helper()

	return startLoaded(t, state, "")
}

// startLoaded is startLoading with tool 0 reporting material.
func startLoaded(t *testing.T, state, material string) *loading {
	t.Helper()

	start := printer("p1", map[connectorapi.ToolID]tool{"0": {material: &material}})
	start.State[statePath] = encode(state)
	w := follow(t, start)
	w.start(t)

	m, err := w.store.CreateCustom(w.ctx, "alice", stock.MaterialFields{
		Name: "Galaxy", Class: "FFF", Type: "PLA", Abbreviation: "PLA",
	})
	if err != nil {
		t.Fatal(err)
	}

	return &loading{world: w, material: m}
}

// state sends what the host publishes for a change of p1's state: the /state
// sample and its state-changed fact, in that order.
func (l *loading) state(t *testing.T, from, to string) {
	t.Helper()

	l.bus.send(t, busapi.Window{
		Telemetry: []json.RawMessage{sample(statePath, to)},
		Events:    []json.RawMessage{stateFact(from, to)},
	})
}

func stateFact(from, to string) json.RawMessage {
	return encode(event.Envelope{
		Type: event.TypeDeviceStateChanged, Subject: "device:p1", Class: event.ClassState,
		Data: encode(event.StateChanged{DeviceID: "p1", From: from, To: to}),
	})
}

func (l *loading) report(t *testing.T, material string) {
	t.Helper()

	path := connectorapi.ToolPath("0", connectorapi.MaterialAbbreviation)
	l.bus.send(t, busapi.Window{Telemetry: []json.RawMessage{sample(path, material)}})
}

func (l *loading) load() Load {
	p, _ := l.follower.Printer("p1")
	return p.Load
}

// choose picks the material for tool 0 during the running load.
func (l *loading) choose(t *testing.T) {
	t.Helper()

	l.pick(t, Pending{MaterialUUID: l.material.UUID})
}

// pick keeps c, as alice's, for tool 0 during the running load.
func (l *loading) pick(t *testing.T, c Pending) {
	t.Helper()

	id := l.load().ForTool("0")
	if id == "" {
		t.Fatal("no load runs on tool 0")
	}

	c.By, c.LoadID = "alice", id
	if !l.follower.Choose("p1", "0", c) {
		t.Fatal("the follower refused a choice during the load")
	}
}

func (l *loading) pending(t *testing.T) Pending {
	t.Helper()

	p, ok := l.load().Pending("0")
	if !ok {
		t.Fatal("the choice is gone")
	}

	return p
}

// An MK4 loads from its menu as one BUSY period, and marks the material
// loaded at the purge, still busy. After a stopped print it answers STOPPED
// again once the load is done.
func TestALoadFinishesInAnyStandby(t *testing.T) {
	for _, standby := range []string{"IDLE", "FINISHED", "STOPPED"} {
		t.Run(standby, func(t *testing.T) {
			empty := ""
			start := printer("p1", map[connectorapi.ToolID]tool{"0": {material: &empty}})
			start.State[statePath] = encode(standby)
			w := follow(t, start)
			w.start(t)

			state := func(from, to string) {
				w.bus.send(t, busapi.Window{
					Telemetry: []json.RawMessage{sample(statePath, to)},
					Events: []json.RawMessage{encode(event.Envelope{
						Type: event.TypeDeviceStateChanged, Subject: "device:p1", Class: event.ClassState,
						Data: encode(event.StateChanged{DeviceID: "p1", From: from, To: to}),
					})},
				})
			}
			load := func() Load {
				p, _ := w.follower.Printer("p1")
				return p.Load
			}

			state(standby, "BUSY")
			id := load().ForTool("0")
			if id == "" {
				t.Fatal("no load runs on tool 0")
			}

			material := connectorapi.ToolPath("0", connectorapi.MaterialAbbreviation)
			w.bus.send(t, busapi.Window{Telemetry: []json.RawMessage{sample(material, "PLA")}})
			state("BUSY", standby)

			if got := load(); got.ForTool("0") != id || !got.Finished {
				t.Fatalf("the load after %s is %+v, want %s finished", standby, got, id)
			}
		})
	}
}

func TestAChoiceIsAssignedWhenTheLoadFinishes(t *testing.T) {
	for _, standby := range []string{"IDLE", "FINISHED", "STOPPED"} {
		t.Run(standby, func(t *testing.T) {
			l := startLoading(t, standby)
			l.state(t, standby, "BUSY")
			l.choose(t)
			l.report(t, "PLA")

			if p := l.pending(t); p.State != Waiting {
				t.Fatalf("the choice settled while the printer was busy: %+v", p)
			}

			if got := l.assignments(t, "p1")["0"]; got.By == stock.ByPerson {
				t.Fatalf("the choice was written before the load finished: %+v", got)
			}

			l.state(t, "BUSY", standby)

			if p := l.pending(t); p.State != Assigned {
				t.Fatalf("the finished load left the choice %+v", p)
			}

			got := l.assignments(t, "p1")["0"]
			if got.By != stock.ByPerson || got.MaterialUUID != l.material.UUID {
				t.Fatalf("the tool holds %+v", got)
			}
		})
	}
}

func TestARefusedChoiceIsDiscardedWithItsReason(t *testing.T) {
	l := startLoading(t, "IDLE")
	l.state(t, "IDLE", "BUSY")
	l.choose(t)
	l.report(t, "PETG")
	l.state(t, "BUSY", "IDLE")

	if p := l.pending(t); p.State != Discarded || p.Reason != assign.ReportedLoaded {
		t.Fatalf("a choice the report does not match left %+v", p)
	}

	if got := l.assignments(t, "p1")["0"]; got.By == stock.ByPerson || got.Abbreviation != "PETG" {
		t.Fatalf("the tool holds %+v", got)
	}
}

func TestAnInterruptedChoiceIsDiscarded(t *testing.T) {
	enabled := connectorapi.ToolPath("0", connectorapi.ToolEnabled)

	for _, tc := range []struct {
		name      string
		interrupt func(t *testing.T, l *loading)
	}{
		{"the printer disconnects", func(t *testing.T, l *loading) {
			p := printer("p1", map[connectorapi.ToolID]tool{"0": pla("")})
			p.Connected = false
			l.fleet.set(p)
			l.bus.send(t, busapi.Window{Events: []json.RawMessage{encode(event.Envelope{
				Type: event.TypeDevicePresenceChanged, Subject: "device:p1", Class: event.ClassState,
			})}})
		}},
		{"a new load starts", func(t *testing.T, l *loading) {
			l.bus.send(t, busapi.Window{Events: []json.RawMessage{
				stateFact("BUSY", "IDLE"), stateFact("IDLE", "BUSY"),
			}})
		}},
		{"the tool is lost", func(t *testing.T, l *loading) {
			l.bus.send(t, busapi.Window{Telemetry: []json.RawMessage{sample(enabled, false)}})
			l.bus.send(t, busapi.Window{Telemetry: []json.RawMessage{sample(enabled, true)}})
			l.state(t, "BUSY", "IDLE")
		}},
		{"the printer starts printing", func(t *testing.T, l *loading) {
			l.state(t, "BUSY", "PRINTING")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := startLoading(t, "IDLE")
			l.state(t, "IDLE", "BUSY")
			l.choose(t)
			l.report(t, "PLA")
			tc.interrupt(t, l)

			if p := l.pending(t); p.State != Discarded || p.Reason != assign.LoadInterrupted {
				t.Fatalf("the interrupted choice is %+v", p)
			}

			if got := l.assignments(t, "p1")["0"]; got.By == stock.ByPerson {
				t.Fatalf("an interrupted choice was written: %+v", got)
			}
		})
	}
}

func TestACancelledChoiceIsNotAssigned(t *testing.T) {
	l := startLoading(t, "IDLE")
	l.state(t, "IDLE", "BUSY")
	l.choose(t)
	l.follower.Dismiss("p1", "0")
	l.report(t, "PLA")
	l.state(t, "BUSY", "IDLE")

	if _, ok := l.load().Pending("0"); ok {
		t.Fatal("the cancelled choice came back")
	}

	if got := l.assignments(t, "p1")["0"]; got.By == stock.ByPerson {
		t.Fatalf("a cancelled choice was written: %+v", got)
	}
}

// A new subscription may have missed the end of the load, so the follower
// forgets every choice.
func TestAResubscribeForgetsTheChoice(t *testing.T) {
	l := startLoading(t, "IDLE")
	l.state(t, "IDLE", "BUSY")
	l.choose(t)
	l.bus.send(t, busapi.Window{Resync: true})

	if _, ok := l.load().Pending("0"); ok {
		t.Fatal("the choice outlived a resync")
	}
}

func TestAChoiceNeedsARunningLoad(t *testing.T) {
	l := startLoading(t, "IDLE")
	l.state(t, "IDLE", "BUSY")
	id := l.load().ForTool("0")
	l.state(t, "BUSY", "IDLE")

	if l.follower.Choose("p1", "0", Pending{MaterialUUID: l.material.UUID, By: "alice", LoadID: id}) {
		t.Fatal("the follower kept a choice for a finished load")
	}

	if l.follower.Choose("p1", "0", Pending{MaterialUUID: l.material.UUID, By: "alice", LoadID: "other"}) {
		t.Fatal("the follower kept a choice for another load")
	}
}

// A filament change the person cancels before the unload ends with the old
// filament in, and the same type reported. Nothing says the spool changed.
func TestAChangeCancelledBeforeTheUnloadIsNotAssigned(t *testing.T) {
	l := startLoaded(t, "IDLE", "PLA")
	l.state(t, "IDLE", "BUSY")
	l.choose(t)
	l.state(t, "BUSY", "IDLE")

	if p := l.pending(t); p.State != Discarded || p.Reason != assign.NotLoaded {
		t.Fatalf("a load that never emptied the tool left %+v", p)
	}

	if got := l.assignments(t, "p1")["0"]; got.By == stock.ByPerson {
		t.Fatalf("the tool holds %+v", got)
	}
}

// An MMU slot never reports itself empty on a load to the nozzle or an
// unload back to the MMU, and keeps its filament through both.
func TestAChoiceOnAnMMUSlotNeedsNoEmptyTool(t *testing.T) {
	start := printer("p1", map[connectorapi.ToolID]tool{"0": {}, "0.0": pla("")})
	start.State[connectorapi.ToolPath("0.0", connectorapi.ToolType)] = encode(connectorapi.ToolTypeFeederSlot)
	w := follow(t, start)
	w.start(t)

	m, err := w.store.CreateCustom(w.ctx, "alice", stock.MaterialFields{
		Name: "Galaxy", Class: "FFF", Type: "PLA", Abbreviation: "PLA",
	})
	if err != nil {
		t.Fatal(err)
	}

	l := &loading{world: w, material: m}
	l.state(t, "IDLE", "BUSY")

	if !l.follower.Choose("p1", "0.0", Pending{MaterialUUID: m.UUID, By: "alice", LoadID: l.load().ForTool("0.0")}) {
		t.Fatal("the follower refused a choice during the load")
	}

	l.state(t, "BUSY", "IDLE")

	if p, _ := l.load().Pending("0.0"); p.State != Assigned {
		t.Fatalf("the slot's choice left %+v", p)
	}

	if got := l.assignments(t, "p1")["0.0"]; got.By != stock.ByPerson || got.MaterialUUID != m.UUID {
		t.Fatalf("the slot holds %+v", got)
	}
}

// A filament change unloads first, so the tool reports no material for a
// while, then the new one.
func TestAChangeThroughAnEmptyToolIsAssigned(t *testing.T) {
	l := startLoaded(t, "IDLE", "PLA")
	l.state(t, "IDLE", "BUSY")
	l.choose(t)
	l.report(t, "")
	l.report(t, "PLA")
	l.state(t, "BUSY", "IDLE")

	if p := l.pending(t); p.State != Assigned {
		t.Fatalf("the change left %+v", p)
	}

	if got := l.assignments(t, "p1")["0"]; got.By != stock.ByPerson || got.MaterialUUID != l.material.UUID {
		t.Fatalf("the tool holds %+v", got)
	}
}

func TestASpoolChoiceIsAssigned(t *testing.T) {
	l := startLoading(t, "IDLE")
	sp := l.spool(t)
	l.state(t, "IDLE", "BUSY")
	l.pick(t, Pending{SpoolID: &sp.ID})
	l.report(t, "PLA")
	l.state(t, "BUSY", "IDLE")

	if p := l.pending(t); p.State != Assigned {
		t.Fatalf("the spool choice left %+v", p)
	}

	if got := l.assignments(t, "p1")["0"]; got.SpoolID == nil || *got.SpoolID != sp.ID {
		t.Fatalf("the tool holds %+v", got)
	}
}

// A printer that reads the spool's tag puts that spool on the tool itself.
// A choice of the same spool counts as assigned, another one is discarded.
func TestATagReadDuringTheLoadDecides(t *testing.T) {
	for _, tc := range []struct {
		name  string
		same  bool
		state string
	}{
		{"the same spool", true, Assigned},
		{"another spool", false, Discarded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := startLoading(t, "IDLE")
			tagged, other := l.spool(t), l.spool(t)
			l.state(t, "IDLE", "BUSY")

			picked := other.ID
			if tc.same {
				picked = tagged.ID
			}

			l.pick(t, Pending{SpoolID: &picked})
			l.bus.send(t, busapi.Window{Telemetry: []json.RawMessage{
				sample(connectorapi.ToolPath("0", connectorapi.MaterialAbbreviation), "PLA"),
				sample(connectorapi.ToolPath("0", connectorapi.MaterialInstanceUUID), tagged.UUID),
			}})
			l.state(t, "BUSY", "IDLE")

			p := l.pending(t)
			if p.State != tc.state || (tc.state == Discarded && p.Reason != assign.ReadOffTag) {
				t.Fatalf("the choice is %+v, want %s", p, tc.state)
			}

			if got := l.assignments(t, "p1")["0"]; got.SpoolID == nil || *got.SpoolID != tagged.ID {
				t.Fatalf("the tool holds %+v, want the tagged spool", got)
			}
		})
	}
}

// A choice the stock refuses at the end of the load is discarded with the
// stock's reason, as a direct assign is refused with it.
func TestTheStockRefusesAChoiceWithAReason(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reason assign.Reason
		change func(t *testing.T, l *loading, sp stock.Spool)
	}{
		{"the spool went on another tool", assign.SpoolOnAnotherTool, func(t *testing.T, l *loading, sp stock.Spool) {
			if _, err := l.store.Assign(l.ctx, "alice", stock.Assignment{
				DeviceID: "p2", ToolID: "0", SpoolID: &sp.ID, By: stock.ByPerson,
			}); err != nil {
				t.Fatal(err)
			}
		}},
		{"the spool was archived", assign.SpoolArchived, func(t *testing.T, l *loading, sp stock.Spool) {
			if _, err := l.store.UpdateSpool(l.ctx, sp.ID, stock.SpoolPatch{Archived: new(true)}); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := startLoading(t, "IDLE")
			sp := l.spool(t)
			l.state(t, "IDLE", "BUSY")
			l.pick(t, Pending{SpoolID: &sp.ID})
			tc.change(t, l, sp)
			l.report(t, "PLA")
			l.state(t, "BUSY", "IDLE")

			if p := l.pending(t); p.State != Discarded || p.Reason != tc.reason {
				t.Fatalf("the choice is %+v, want discarded with %s", p, tc.reason)
			}
		})
	}

	t.Run("the material was deleted", func(t *testing.T) {
		l := startLoading(t, "IDLE")
		l.state(t, "IDLE", "BUSY")
		l.choose(t)

		if err := l.store.DeleteCustom(l.ctx, "alice", l.material.UUID); err != nil {
			t.Fatal(err)
		}

		l.report(t, "PLA")
		l.state(t, "BUSY", "IDLE")

		if p := l.pending(t); p.State != Discarded || p.Reason != assign.ChoiceGone {
			t.Fatalf("the choice is %+v", p)
		}
	})
}

// failPersonWrites makes the store fail to write a person's assignment, as
// a database that breaks for a moment.
func (l *loading) failPersonWrites(t *testing.T) (heal func()) {
	t.Helper()

	for _, event := range []string{"INSERT", "UPDATE"} {
		if _, err := l.db.ExecContext(l.ctx, `CREATE TRIGGER fail_`+event+` BEFORE `+event+
			` ON assignments WHEN NEW.assigned_by = 'person' BEGIN SELECT RAISE(ABORT, 'broken'); END`); err != nil {
			t.Fatal(err)
		}
	}

	return func() {
		for _, event := range []string{"INSERT", "UPDATE"} {
			if _, err := l.db.ExecContext(l.ctx, `DROP TRIGGER fail_`+event); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// A write that fails for no reason the rules or the stock give is tried
// again in the next windows, a few times at most.
func TestAFailedWriteIsTriedAgain(t *testing.T) {
	t.Run("and goes through", func(t *testing.T) {
		l := startLoading(t, "IDLE")
		l.state(t, "IDLE", "BUSY")
		l.choose(t)
		l.report(t, "PLA")
		heal := l.failPersonWrites(t)
		l.state(t, "BUSY", "IDLE")

		if p := l.pending(t); p.State != Waiting {
			t.Fatalf("a failed write left %+v", p)
		}

		heal()
		l.bus.send(t, busapi.Window{})

		if p := l.pending(t); p.State != Assigned {
			t.Fatalf("the retry left %+v", p)
		}
	})

	t.Run("until it gives up", func(t *testing.T) {
		l := startLoading(t, "IDLE")
		l.state(t, "IDLE", "BUSY")
		l.choose(t)
		l.report(t, "PLA")
		l.failPersonWrites(t)
		l.state(t, "BUSY", "IDLE")

		for range writeTries - 1 {
			l.bus.send(t, busapi.Window{})
		}

		if p := l.pending(t); p.State != Discarded || p.Reason != "" {
			t.Fatalf("after %d failed writes the choice is %+v", writeTries, p)
		}
	})
}

// The follower reads the choices, then writes each. A choice cancelled in
// between is not written.
func TestAChoiceCancelledBeforeItsWriteIsNotWritten(t *testing.T) {
	l := startLoading(t, "IDLE")
	l.state(t, "IDLE", "BUSY")
	l.choose(t)
	read := l.pending(t)
	l.report(t, "PLA")
	l.follower.Dismiss("p1", "0")

	l.follower.mu.Lock()
	load := l.follower.loads["p1"]
	load.Finished = true
	l.follower.loads["p1"] = load
	l.follower.mu.Unlock()

	if _, _, err := l.follower.assignChoice(l.ctx, "p1", "0", read); !errors.Is(err, errSuperseded) {
		t.Fatalf("the write of a cancelled choice answered %v", err)
	}

	if got := l.assignments(t, "p1")["0"]; got.By == stock.ByPerson {
		t.Fatalf("a cancelled choice was written: %+v", got)
	}
}

// An assigned choice stays shown until the next load, also when the
// printer starts printing right after.
func TestAnAssignedChoiceStaysUntilTheNextLoad(t *testing.T) {
	l := startLoading(t, "IDLE")
	l.state(t, "IDLE", "BUSY")
	l.choose(t)
	l.report(t, "PLA")
	l.state(t, "BUSY", "IDLE")
	l.state(t, "IDLE", "PRINTING")

	if p := l.pending(t); p.State != Assigned {
		t.Fatalf("a print after the load left %+v", p)
	}

	l.state(t, "PRINTING", "IDLE")
	l.state(t, "IDLE", "BUSY")

	if p, ok := l.load().Pending("0"); ok {
		t.Fatalf("the next load kept %+v", p)
	}
}
