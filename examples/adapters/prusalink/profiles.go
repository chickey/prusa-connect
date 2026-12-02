package prusalink

import _ "embed"

//go:embed profiles.json
var embeddedProfiles []byte

// ProfileData returns the driver's capability profiles as a JSON document.
// It satisfies connectorapi.Profiler, which lets the host resolve capabilities
// for the MK3S, MK2.5S and PrusaLink models without requiring this module to
// import the core's internal profile package.
func (d *Driver) ProfileData() ([]byte, error) { return embeddedProfiles, nil }
