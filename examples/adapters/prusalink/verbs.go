package prusalink

import "github.com/prusa3d/prusa-connect/sdk/connectorapi"

// The capabilities this dialect can carry out. Every key is one the published
// vocabulary already names, so a client that drives a Prusa Buddy printer
// drives a PrusaLink (Marlin firmware) printer with the same words.
const (
	// VerbSendStateInfo reads the printer's state and moves nothing, which
	// is what makes it the verb a conformance run may send.
	VerbSendStateInfo = connectorapi.Capability("core.command.send_state_info")
	// VerbPausePrint pauses the running print.
	VerbPausePrint = connectorapi.Capability("core.command.pause_print")
	// VerbResumePrint resumes a paused print.
	VerbResumePrint = connectorapi.Capability("core.command.resume_print")
	// VerbStopPrint cancels the running print.
	VerbStopPrint = connectorapi.Capability("core.command.stop_print")
)
