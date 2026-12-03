package simulator_test

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prusa3d/prusa-connect/internal/printer/simulator"
)

// TestAPrintIsAnnouncedAsTheFirmwareAnnouncesIt is the job numbers on what a
// print start sends, as Buddy firmware puts them there, and the STATE_CHANGED
// before the first telemetry frame.
//
// The firmware puts the job number on the envelope of every event but ACCEPTED
// and REJECTED while the machine holds a print, never inside JOB_INFO's data,
// and sends a STATE_CHANGED for every change of its state before the telemetry
// frame that says the same. The order of the events before it is the
// simulator's own and not the firmware's.
func TestAPrintIsAnnouncedAsTheFirmwareAnnouncesIt(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		messages := make(chan observed, 64)
		sessions := make(chan string, 8)

		host := newHost(t)
		host.onMessage = func(fingerprint string, payload map[string]any) {
			messages <- observed{fingerprint: fingerprint, payload: payload}
		}
		host.onSession = func(fingerprint string) { sessions <- fingerprint }

		printer, err := simulator.New(simulator.Config{
			Model:          "MK4",
			BaseURL:        host.baseURL(),
			Dial:           host.dial,
			IdlePeriod:     time.Hour,
			PrintingPeriod: time.Second,
			JobFrames:      2,
		})
		if err != nil {
			t.Fatalf("new printer: %v", err)
		}

		ctx, cancel := context.WithCancel(t.Context())

		if registerErr := printer.Register(ctx); registerErr != nil {
			t.Fatalf("register: %v", registerErr)
		}

		done := make(chan error, 1)
		go func() { done <- printer.Run(ctx) }()

		<-sessions

		printer.SetJobID(547)

		if _, sendErr := host.send(printer.Fingerprint(), "START_PRINT",
			map[string]any{"path": "/usb/tangle.bgcode"}); sendErr != nil {
			t.Fatalf("send START_PRINT: %v", sendErr)
		}

		var seen []string

		for message := range messages {
			event, isEvent := message.payload["event"].(string)
			if !isEvent {
				break
			}

			seen = append(seen, event+" "+jobNumber(message.payload))

			if event == "JOB_INFO" {
				if data, _ := message.payload["data"].(map[string]any); data["job_id"] != nil {
					t.Errorf("JOB_INFO carries job_id %v in its data, and the firmware puts it only "+
						"on the envelope", data["job_id"])
				}
			}
		}

		want := []string{"FINISHED 547", "JOB_INFO 547", "CANCELABLE_CHANGED 547", "STATE_CHANGED 547"}
		if !slices.Equal(seen, want) {
			t.Fatalf("before the first telemetry frame the print sent %v, want %v", seen, want)
		}

		// The print runs to its end. The machine holds no print then, so the
		// STATE_CHANGED that says so names no job.
		ended := awaitEvent(t, messages, "STATE_CHANGED")
		if got := ended["state"]; got != "FINISHED" {
			t.Fatalf("the next STATE_CHANGED says %v, want FINISHED", got)
		}

		if got := jobNumber(ended); got != "-" {
			t.Fatalf("the STATE_CHANGED for a finished print names job %s, want none", got)
		}

		cancel()
		<-done
		host.stop()
	})
}

// jobNumber is the job number on an event's envelope, or "-" for none.
func jobNumber(payload map[string]any) string {
	id, carried := payload["job_id"].(float64)
	if !carried {
		return "-"
	}

	return strconv.Itoa(int(id))
}
