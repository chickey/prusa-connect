package prusalink

// The states this dialect reports at /state, the moves between them, and the
// verbs each one accepts.
//
// PrusaLink (Marlin firmware on MK3S/MK2.5S) reports these printer states via
// GET /api/v1/status. The state word arrives as upper case in the API
// response, so the mapping below is a direct pass-through. ATTENTION means
// the printer needs user action (door open, filament runout, preheat).

import "github.com/prusa3d/prusa-connect/sdk/connectorapi"

// The state words, as the PrusaLink API reports them.
const (
	stateIdle      connectorapi.StateName = "IDLE"
	stateReady     connectorapi.StateName = "READY"
	statePrinting  connectorapi.StateName = "PRINTING"
	statePaused    connectorapi.StateName = "PAUSED"
	stateFinished  connectorapi.StateName = "FINISHED"
	stateStopped   connectorapi.StateName = "STOPPED"
	stateError     connectorapi.StateName = "ERROR"
	stateAttention connectorapi.StateName = "ATTENTION"
	stateBusy      connectorapi.StateName = "BUSY"
)

// states is this dialect's declared state set.
func states() connectorapi.StateSet {
	// gcodeControls are verbs available whenever the printer is not actively
	// moving under a print job: temperature adjustment, homing and motor release.
	gcodeControls := []connectorapi.Capability{
		VerbSetNozzleTemp,
		VerbSetBedTemp,
		VerbDisableSteppers,
		VerbHome,
	}

	// fileVerbs are available in every state: browsing and deleting files does
	// not depend on whether a print is running (the printer may refuse a delete
	// during a print at the API level, but the verb is always offered).
	fileVerbs := []connectorapi.Capability{
		VerbSendInfo,
		VerbSendFileInfo,
		VerbDeleteFile,
	}

	idle := append(append([]connectorapi.Capability{VerbSendStateInfo}, gcodeControls...), fileVerbs...)
	// A printer whose bed may hold the last print can be marked clear.
	settled := append([]connectorapi.Capability{VerbSetPrinterReady}, idle...)

	// During a print the user may also adjust speed and flow but must not home
	// or disable motors; temperature control is still allowed.
	printGcode := []connectorapi.Capability{
		VerbSetNozzleTemp,
		VerbSetBedTemp,
		VerbSetSpeed,
		VerbSetFlow,
	}
	printable := append(append(
		[]connectorapi.Capability{VerbPausePrint, VerbStopPrint, VerbSendStateInfo},
		printGcode...), fileVerbs...)
	pausable := append(append(
		[]connectorapi.Capability{VerbResumePrint, VerbStopPrint, VerbSendStateInfo},
		printGcode...), fileVerbs...)

	return connectorapi.StateSet{
		States: []connectorapi.DeviceState{
			{Name: stateIdle, DisplayName: "Idle", Accepts: settled},
			{Name: stateReady, DisplayName: "Ready", Accepts: idle},
			{Name: statePrinting, DisplayName: "Printing", Accepts: printable},
			{Name: statePaused, DisplayName: "Paused", Accepts: pausable},
			{Name: stateFinished, DisplayName: "Finished", Accepts: settled},
			{Name: stateStopped, DisplayName: "Stopped", Accepts: settled},
			{Name: stateError, DisplayName: "Error", Accepts: idle},
			{Name: stateAttention, DisplayName: "Attention", Accepts: idle},
			{Name: stateBusy, DisplayName: "Busy", Accepts: idle},
		},
		Transitions: []connectorapi.Transition{
			// Machine-driven moves into printing.
			{From: stateIdle, To: statePrinting},
			{From: stateFinished, To: statePrinting},
			{From: stateStopped, To: statePrinting},
			{From: stateError, To: statePrinting},
			{From: stateAttention, To: statePrinting},
			{From: stateBusy, To: statePrinting},
			{From: stateReady, To: statePrinting},
			{From: stateReady, To: stateIdle},
			// Verb-driven transitions.
			{From: stateIdle, To: stateReady, Verb: VerbSetPrinterReady},
			{From: stateFinished, To: stateReady, Verb: VerbSetPrinterReady},
			{From: stateStopped, To: stateReady, Verb: VerbSetPrinterReady},
			{From: statePrinting, To: statePaused, Verb: VerbPausePrint},
			{From: statePaused, To: statePrinting, Verb: VerbResumePrint},
			{From: statePrinting, To: stateStopped, Verb: VerbStopPrint},
			{From: statePaused, To: stateStopped, Verb: VerbStopPrint},
			// Machine-driven terminal transitions.
			{From: statePrinting, To: stateFinished},
			{From: statePrinting, To: stateError},
			{From: statePrinting, To: stateAttention},
			{From: statePrinting, To: stateBusy},
			{From: stateFinished, To: stateIdle},
			{From: stateStopped, To: stateIdle},
			{From: stateError, To: stateIdle},
			{From: stateAttention, To: stateIdle},
			{From: stateBusy, To: stateIdle},
		},
	}
}
