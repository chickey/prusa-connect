package printers

import (
	"encoding/json"
	"testing"

	"github.com/prusa3d/prusa-connect/sdk/busapi"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/event"
)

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
