package prusalink

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// Session is one connected PrusaLink printer. It polls the printer's state
// on a fixed interval and translates commands into PrusaLink API calls.
type Session struct {
	identity connectorapi.Identity
	caps     connectorapi.Set

	client       *http.Client
	base         string
	timeout      time.Duration
	pollInterval time.Duration

	// lastJobID is the most recently observed job id. Commands that target a
	// job (pause, resume, stop) read it here rather than making an extra
	// request, because the state poll already holds the current value.
	lastJobID atomic.Int64

	// seenJobID is the job id from the previous poll tick. The poll goroutine
	// is its only reader and writer; no synchronisation is needed. A job is
	// reported to the host only after it has been observed for two consecutive
	// ticks, which eliminates one-tick boot-cycle artefacts that appear when
	// the printer is power-cycled while PrusaLink is running.
	seenJobID int64

	// patches is what the host ranges over. poll is its only writer and
	// therefore its only closer, so Close cannot race a send.
	patches chan connectorapi.StatePatch

	// cancel ends the poll loop. Calling it more than once is safe.
	cancel context.CancelFunc

	// octoFilesAPI is set once we learn that /api/v1/storage returns 404,
	// meaning this firmware only speaks the OctoPrint-compatible /api/files
	// endpoint. The transition is false→true and never reverses.
	octoFilesAPI atomic.Bool

	// sending is true while a file transfer is running. PrusaLink takes one
	// transfer at a time.
	sending atomic.Bool
}

var _ connectorapi.Session = (*Session)(nil)

// newSession builds a session and starts the poll goroutine. The goroutine's
// context is detached from the call that built the session so that the poll
// loop outlives Connect.
func newSession(
	client *http.Client, base string, timeout, pollInterval time.Duration,
	identity connectorapi.Identity, caps connectorapi.Set,
) *Session {
	ctx, cancel := context.WithCancel(context.Background())

	s := &Session{
		identity:     identity,
		caps:         caps,
		client:       client,
		base:         base,
		timeout:      timeout,
		pollInterval: pollInterval,
		patches:      make(chan connectorapi.StatePatch, patchBacklog),
		cancel:       cancel,
	}

	go s.poll(ctx)

	return s
}

// Identity is what this printer said it is.
func (s *Session) Identity() connectorapi.Identity { return s.identity }

// Capabilities is the resolved set and its epoch.
//
// The set is copied out. The contract promises it does not move within an
// epoch, and a caller handed the live map can move it.
//
// The epoch is 1 and never changes: this dialect has no renegotiation.
func (s *Session) Capabilities() (connectorapi.Set, uint64) { return s.caps.Clone(), 1 }

// State is the addressable state tree's update channel. It closes when the
// session closes.
func (s *Session) State() <-chan connectorapi.StatePatch { return s.patches }

// Close releases the session. It is safe to call more than once.
func (s *Session) Close() error {
	s.cancel()

	return nil
}

// Do sends one command to the printer and reports what it made of it.
//
// The arguments were validated against Capabilities before this was reached,
// which is why nothing here re-checks a value this driver declared.
func (s *Session) Do(ctx context.Context, cmd connectorapi.Command) (connectorapi.Result, error) {
	if !s.caps.Has(cmd.Verb) {
		return connectorapi.Result{}, connectorapi.CapabilityNotSupported.
			New("the printer does not have that capability").
			With(fault.StringParam("verb", cmd.Verb.String()))
	}

	if cmd.Verb == VerbSendStateInfo {
		return s.doSendStateInfo(ctx)
	}

	switch cmd.Verb {
	case VerbStartPrint:
		return s.startPrint(ctx, cmd.Args[startPrintArgument])
	case VerbPausePrint, VerbResumePrint, VerbStopPrint:
		return s.doJobCommand(ctx, cmd.Verb)
	case VerbSetNozzleTemp:
		return s.doGCodeCommand(ctx, fmt.Sprintf("M104 S%s", cmd.Args["nozzle_temperature"]))
	case VerbSetBedTemp:
		return s.doGCodeCommand(ctx, fmt.Sprintf("M140 S%s", cmd.Args["bed_temperature"]))
	case VerbDisableSteppers:
		return s.doGCodeCommand(ctx, "M84")
	case VerbHome:
		if axis := cmd.Args["axis"]; axis != "" {
			return s.doGCodeCommand(ctx, fmt.Sprintf("G28 %s", axis))
		}
		return s.doGCodeCommand(ctx, "G28")
	case VerbSetSpeed:
		return s.doGCodeCommand(ctx, fmt.Sprintf("M220 S%s", cmd.Args["speed"]))
	case VerbSetFlow:
		return s.doGCodeCommand(ctx, fmt.Sprintf("M221 S%s", cmd.Args["flow"]))
	}

	return connectorapi.Result{}, fmt.Errorf("prusalink: unhandled verb %s", cmd.Verb)
}

// doSendStateInfo fetches the current status and returns a successful result.
// The patches sent as a side-effect update the host's state tree.
func (s *Session) doSendStateInfo(ctx context.Context) (connectorapi.Result, error) {
	if err := s.fetchAndReport(ctx); err != nil {
		return connectorapi.Result{}, err
	}

	return connectorapi.Result{OK: true}, nil
}

// doJobCommand sends pause, resume or stop to the printer.
func (s *Session) doJobCommand(ctx context.Context, verb connectorapi.Capability) (connectorapi.Result, error) {
	jobID := s.lastJobID.Load()
	if jobID == 0 {
		return connectorapi.Result{OK: false, MachineReason: "no active job"},
			NoActiveJob.New("no active job")
	}

	id := strconv.FormatInt(jobID, 10)

	var method, path string

	switch verb {
	case VerbPausePrint:
		method = http.MethodPut
		path = s.base + "/api/v1/job/" + id + "/pause"
	case VerbResumePrint:
		method = http.MethodPut
		path = s.base + "/api/v1/job/" + id + "/resume"
	case VerbStopPrint:
		method = http.MethodDelete
		path = s.base + "/api/v1/job/" + id
	}

	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(callCtx, method, path, nil)
	if err != nil {
		return connectorapi.Result{}, fmt.Errorf("prusalink: build %s request: %w", verb, err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return connectorapi.Result{}, unreachable(s.base, verb.String()+" request failed").Wrap(err)
	}

	defer func() { _ = resp.Body.Close() }()

	// PrusaLink returns 204 No Content on success. 409 Conflict means the
	// printer is in a state that does not accept the command.
	if resp.StatusCode == http.StatusConflict {
		return connectorapi.Result{OK: false, MachineReason: "conflict: " + resp.Status}, nil
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return connectorapi.Result{OK: false, MachineReason: resp.Status}, nil
	}

	return connectorapi.Result{OK: true}, nil
}

// doGCodeCommand sends a single G-code line to the printer via the PrusaLink
// gcode endpoint (POST /api/v1/printer/gcode).
func (s *Session) doGCodeCommand(ctx context.Context, gcode string) (connectorapi.Result, error) {
	type gcodeRequest struct {
		Script string `json:"script"`
	}

	body, err := json.Marshal(gcodeRequest{Script: gcode})
	if err != nil {
		return connectorapi.Result{}, fmt.Errorf("prusalink: marshal gcode request: %w", err)
	}

	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(callCtx, http.MethodPost,
		s.base+"/api/v1/printer/gcode", bytes.NewReader(body))
	if err != nil {
		return connectorapi.Result{}, fmt.Errorf("prusalink: build gcode request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return connectorapi.Result{}, unreachable(s.base, "gcode request failed").Wrap(err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusConflict {
		return connectorapi.Result{OK: false, MachineReason: "conflict: " + resp.Status}, nil
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return connectorapi.Result{OK: false, MachineReason: resp.Status}, nil
	}

	return connectorapi.Result{OK: true}, nil
}

// poll loops, fetching the printer's state and writing patches to the channel.
// It is the only writer to patches and therefore its only closer.
func (s *Session) poll(ctx context.Context) {
	defer close(s.patches)

	// Fetch immediately on connect so the host has data at once.
	_ = s.fetchAndReport(ctx)

	ticker := time.NewTicker(s.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.fetchAndReport(ctx)
		}
	}
}

// fetchAndReport fetches /api/v1/status, builds state patches, and queues
// them. A network error does not close the session: a printer that is briefly
// unreachable reconnects on the next tick.
func (s *Session) fetchAndReport(ctx context.Context) error {
	status, err := getJSON[statusResponse](ctx, s.client, s.timeout, s.base+"/api/v1/status")
	if err != nil {
		return err
	}

	var currentJobID int64
	if status.Job != nil {
		currentJobID = int64(status.Job.ID)
	}

	// Remember the job id for commands that need it (always, even before
	// the debounce clears it for reporting).
	s.lastJobID.Store(currentJobID)

	// Only report job info once we have seen the same job id twice in a row.
	// A single-tick id is a boot-cycle artefact (the printer flashes a job
	// during its startup sequence); a real print persists across ticks.
	reportJob := currentJobID != 0 && currentJobID == s.seenJobID
	s.seenJobID = currentJobID

	for _, p := range patchesFromStatus(status, reportJob) {
		s.report(p)
	}

	return nil
}

// patchesFromStatus converts a status response into the state tree patches
// the host expects. reportJob gates whether job fields are included; pass
// false to suppress job info until it has been confirmed across two ticks.
func patchesFromStatus(status statusResponse, reportJob bool) []connectorapi.StatePatch {
	var patches []connectorapi.StatePatch

	p := status.Printer

	patches = append(patches,
		patch("/state", p.State),
		patch("/tools/0/nozzle_temp", p.TempNozzle),
		patch("/tools/0/nozzle_target_temp", p.TargetNozzle),
		patch("/temperature/bed", p.TempBed),
		patch("/temperature/bed_target", p.TargetBed),
	)

	if reportJob && status.Job != nil && status.Job.ID != 0 {
		j := status.Job
		patches = append(patches,
			patch(connectorapi.JobIDPath, strconv.Itoa(j.ID)),
			patch(connectorapi.JobProgressPath, int(j.Progress)),
			patch(connectorapi.JobTimePrintingPath, j.TimePrinting),
			patch(connectorapi.JobTimeRemainingPath, j.TimeRemaining),
		)
	}

	return patches
}

// patch builds one StatePatch by marshalling the value to JSON.
func patch(path string, value any) connectorapi.StatePatch {
	raw, _ := json.Marshal(value)

	return connectorapi.StatePatch{Path: path, Value: raw}
}

// report queues one patch for the host without blocking. If the channel is
// full the patch is dropped: polling means the next tick will refresh all
// fields, so a dropped reading is at most one interval stale.
func (s *Session) report(p connectorapi.StatePatch) {
	select {
	case s.patches <- p:
	default:
	}
}
