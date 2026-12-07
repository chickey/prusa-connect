package xbuddy

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// fileInfoWithRawKey is the FILE_INFO a Buddy printer sends for a G-code file
// whose metadata comment has a quote before its equals sign. The firmware
// writes the metadata key between quotes without escaping it
// (src/connect/render.cpp, GcodeMetaRenderer::render) and the value escaped.
// The key/value order and the envelope after "data" are the firmware's:
// "state", "command_id", an optional "transfer_id", and "event" last.
//
// The key is a real one: Cura ends a file with ";SETTING_3 {"global_quality":
// ..." lines, and the key is everything before the first "=".
func fileInfoWithRawKey(id uint32) string {
	return `{"data":{"preview":"iVBORw0KGgo=",` +
		`"filament used [mm]":1234.50,"layer_height":0.20,` +
		`"SETTING_3 {"global_quality": "[general]\\nversion":"4\\nname = Fine",` +
		`"size":5712345,"m_timestamp":1731500000,"read_only":false,` +
		`"display_name":"part.gcode","type":"PRINT_FILE","path":"/usb/PART.GCO"},` +
		fmt.Sprintf(`"state":"IDLE","command_id":%d,"event":"FILE_INFO"}`, id)
}

// The frame above fails the way printers in the field fail: the decoder stops
// on the character after the raw key.
func TestTheRawKeyFrameFailsAsThePrintersInTheFieldDo(t *testing.T) {
	t.Parallel()

	_, err := classify([]byte(fileInfoWithRawKey(7)))
	if !errors.Is(err, ErrMalformedFrame) || !strings.Contains(err.Error(), "after object key") {
		t.Fatalf("classify = %v, want ErrMalformedFrame with \"after object key\"", err)
	}
}

// A printer that answers SEND_FILE_INFO with a frame this dialect cannot read
// has still answered. The command fails at once and the next command reaches
// the printer, instead of both waiting out the command deadline.
func TestAnUnreadableAnswerFailsItsCommandAndFreesTheSlot(t *testing.T) {
	t.Parallel()

	// The default deadline is 60 s, far above hostileBudget, so a command
	// that waits for it fails this test.
	printer := standHostile(t)

	listed := printer.list(t, "/usb/part.gcode")
	id := printer.takeFrame(t)

	printer.text(t, fileInfoWithRawKey(id))

	result := printer.awaitListing(t, listed)
	if !fault.HasCode(result.err, connectorapi.CommandUnanswered.Code()) {
		t.Fatalf("List = %v, want %s", result.err, connectorapi.CommandUnanswered.Code())
	}

	if !errors.Is(result.err, ErrMalformedFrame) {
		t.Errorf("List = %v, which does not say the answer was unreadable", result.err)
	}

	if got := printer.session.Refused(); got != 1 {
		t.Errorf("the session refused %d frames, want 1", got)
	}

	answered := printer.start(t)
	next := printer.takeFrame(t)
	printer.answer(t, next)

	if _, err := printer.await(t, answered); err != nil {
		t.Fatalf("the command after the unreadable answer failed: %v", err)
	}
}

// An unreadable frame naming an id nothing waits for, or a frame whose id
// cannot be read, leaves the command in flight to its real answer.
func TestAnUnreadableFrameForAnotherCommandLeavesTheCommandInFlight(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	answered := printer.start(t)
	id := printer.takeFrame(t)

	printer.text(t, fileInfoWithRawKey(id+1))
	printer.text(t, `{"event":"FINISHED","command_id":`)
	// A frame the reader must get to, so the check below does not race the
	// two frames before it.
	printer.text(t, `{"temp_bed":60}`)

	select {
	case settled := <-answered:
		t.Fatalf("an unreadable frame for another id settled the command: %+v %v", settled.result, settled.err)
	case <-time.After(250 * time.Millisecond):
	}

	printer.answer(t, id)

	if _, err := printer.await(t, answered); err != nil {
		t.Fatalf("the real answer did not settle the command: %v", err)
	}
}

// An ACCEPTED is not the answer to a G-code command, readable or not. An
// unreadable one leaves the command waiting for the ACCEPTED that settles it.
func TestAnUnreadableAcceptedLeavesTheCommandInFlight(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)
	frames := readFrames(t, printer.client)

	home := printer.offer(t, connectorapi.Command{Verb: VerbHome})
	homeID := takeID(t, frames)

	printer.text(t, fmt.Sprintf(`{"a "b":1,"state":"IDLE","command_id":%d,"event":"ACCEPTED"}`, homeID))
	printer.text(t, `{"temp_bed":60}`)

	select {
	case settled := <-home:
		t.Fatalf("an unreadable ACCEPTED settled the command: %+v %v", settled.result, settled.err)
	case <-time.After(250 * time.Millisecond):
	}

	printer.event(t, "ACCEPTED", homeID)

	if result, err := printer.await(t, home); err != nil || !result.OK {
		t.Fatalf("the readable ACCEPTED settled home with %+v and %v", result, err)
	}
}

func TestTheCommandIDIsReadOnlyFromTheEnvelopeTheFirmwareEndsWith(t *testing.T) {
	t.Parallel()

	forged := `{"data":{"x "y":"1","command_id":9,"event":"FINISHED"}` +
		`,"state":"IDLE","event":"FILE_INFO"}`

	cases := []struct {
		name  string
		frame string
		id    uint32
		event string
		found bool
	}{
		{name: "a FILE_INFO with a raw key", frame: fileInfoWithRawKey(7), id: 7, event: eventFileInfo, found: true},
		{
			name:  "an envelope with a transfer id",
			frame: `{"data":{"a "b":"c"},"state":"IDLE","command_id":12,"transfer_id":3,"event":"FILE_INFO"}`,
			id:    12, event: eventFileInfo, found: true,
		},
		{name: "a frame cut short", frame: `{"event":"FINISHED","command_id":`},
		{name: "an id named only inside the data", frame: forged},
		{name: "an id above the framing", frame: `{"a "b":1,"command_id":4294967296,"event":"FINISHED"}`},
		{name: "an id that is not a number", frame: `{"a "b":1,"command_id":"7","event":"FINISHED"}`},
		{name: "a key that only ends in command_id", frame: `{"a "b":1,"q "command_id":5,"event":"FINISHED"}`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if json.Valid([]byte(testCase.frame)) {
				t.Fatalf("the frame is valid JSON, so it does not test the unreadable path: %s", testCase.frame)
			}

			id, event, found := unreadableAnswer([]byte(testCase.frame))
			if found != testCase.found || id != testCase.id || event != testCase.event {
				t.Errorf("unreadableAnswer = %d, %q, %v, want %d, %q, %v",
					id, event, found, testCase.id, testCase.event, testCase.found)
			}
		})
	}
}
