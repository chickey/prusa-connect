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
	// VerbSetNozzleTemp sets the hot-end target temperature (M104 Snnn).
	VerbSetNozzleTemp = connectorapi.Capability("core.command.set_nozzle_temperature")
	// VerbSetBedTemp sets the heated-bed target temperature (M140 Snnn).
	VerbSetBedTemp = connectorapi.Capability("core.command.set_bed_temperature")
	// VerbDisableSteppers releases the stepper motors (M84).
	VerbDisableSteppers = connectorapi.Capability("core.command.disable_steppers")
	// VerbHome homes one or all axes (G28).
	VerbHome = connectorapi.Capability("core.command.home")
	// VerbSetSpeed sets the print-speed factor in percent (M220 Snnn).
	VerbSetSpeed = connectorapi.Capability("core.command.set_speed")
	// VerbSetFlow sets the extrusion-flow factor in percent (M221 Snnn).
	VerbSetFlow = connectorapi.Capability("core.command.set_flow")

	// VerbSetPrinterReady marks the bed clear for the next print (M72 S1).
	VerbSetPrinterReady = connectorapi.VerbSetPrinterReady

	// VerbStartPrint starts a print from a file already on the printer's storage.
	VerbStartPrint = connectorapi.Capability("core.command.start_print")

	// VerbSendInfo asks the printer for its identity and storage list.
	VerbSendInfo = connectorapi.VerbSendInfo
	// VerbSendFileInfo asks the printer for the contents of one path.
	VerbSendFileInfo = connectorapi.VerbSendFileInfo
	// VerbFileUpload sends a file to the printer's storage.
	VerbFileUpload = connectorapi.VerbFileUpload
	// VerbDeleteFile removes one file from the printer's storage.
	VerbDeleteFile = connectorapi.VerbDeleteFile
	// VerbDeleteFolder removes a folder and its contents from the printer's storage.
	VerbDeleteFolder = connectorapi.VerbDeleteFolder
)
