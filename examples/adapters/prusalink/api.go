package prusalink

// Wire types for the PrusaLink HTTP API (Marlin firmware, MK3S/MK2.5S).
//
// Field names follow the PrusaLink v1 REST API exactly. Fields this driver
// does not read are left out rather than carried, because a field nothing
// uses is a field nobody keeps correct.

// infoResponse is what GET /api/v1/info answers.
type infoResponse struct {
	Serial         string  `json:"serial"`
	Name           string  `json:"name"`
	Hostname       string  `json:"hostname"`
	NozzleDiameter float64 `json:"nozzle_diameter"`
	MMU            bool    `json:"mmu"`
}

// versionResponse is what GET /api/version answers.
//
// Marlin-based PrusaLink (MK3S/MK2.5S) reports the software version in
// "server" rather than "version". Both fields are decoded so identify() can
// use whichever is non-empty.
type versionResponse struct {
	API     string `json:"api"`
	Version string `json:"version"`
	Server  string `json:"server"`
	Text    string `json:"text"`
}

// statusResponse is what GET /api/v1/status answers.
type statusResponse struct {
	Printer printerStatus `json:"printer"`
	Job     *jobInStatus  `json:"job,omitempty"`
}

type printerStatus struct {
	// State is the printer's own word for what it is doing: IDLE, PRINTING,
	// PAUSED, FINISHED, STOPPED, ERROR, ATTENTION, BUSY.
	State        string  `json:"state"`
	TempNozzle   float64 `json:"temp_nozzle"`
	TargetNozzle float64 `json:"target_nozzle"`
	TempBed      float64 `json:"temp_bed"`
	TargetBed    float64 `json:"target_bed"`
	Filament     string  `json:"filament"`
	// Pointers: a field the firmware leaves out is not a reading of zero.
	AxisZ *float64 `json:"axis_z,omitempty"`
	Speed *float64 `json:"speed,omitempty"`
	Flow  *float64 `json:"flow,omitempty"`
}

type jobInStatus struct {
	ID            int     `json:"id"`
	Progress      float64 `json:"progress"`
	TimeRemaining int     `json:"time_remaining"`
	TimePrinting  int     `json:"time_printing"`
}

// octoFile is a file or folder entry from the OctoPrint-compatible file API
// (/api/files). Older PrusaLink firmware on Marlin-based printers (MK3S,
// MK2.5S) exposes this API instead of /api/v1/files.
type octoFile struct {
	Name     string     `json:"name"`
	Path     string     `json:"path"`
	Type     string     `json:"type"`     // "folder", "machinecode", etc.
	Origin   string     `json:"origin"`   // "sdcard", "local", etc.
	Size     int64      `json:"size"`
	Date     int64      `json:"date"`
	Children []octoFile `json:"children"`
	Refs     octoRefs   `json:"refs"`
}

// octoRefs holds optional URL references in an OctoPrint-compatible file
// response. Thumbnail is a server-relative path to the embedded preview image.
type octoRefs struct {
	Thumbnail string `json:"thumbnail"`
	Icon      string `json:"icon"`
	Download  string `json:"download"`
}

// octoFilesResponse is what GET /api/files and GET /api/files/{location} answer.
type octoFilesResponse struct {
	Files []octoFile `json:"files"`
	Free  int64      `json:"free"`
}

// jobResponse is what GET /api/v1/job answers when a print is on the bed.
type jobResponse struct {
	ID    int     `json:"id"`
	State string  `json:"state"`
	File  jobFile `json:"file"`
}

type jobFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
}
